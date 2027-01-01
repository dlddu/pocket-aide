// Command server is the pocket-aide backend HTTP server.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/dlddu/pocket-aide/backend/internal/affirmations"
	"github.com/dlddu/pocket-aide/backend/internal/apns"
	"github.com/dlddu/pocket-aide/backend/internal/approvalpush"
	"github.com/dlddu/pocket-aide/backend/internal/approvals"
	"github.com/dlddu/pocket-aide/backend/internal/appupdate"
	"github.com/dlddu/pocket-aide/backend/internal/auth"
	"github.com/dlddu/pocket-aide/backend/internal/chat"
	"github.com/dlddu/pocket-aide/backend/internal/commitstatus"
	"github.com/dlddu/pocket-aide/backend/internal/commitstatuspush"
	"github.com/dlddu/pocket-aide/backend/internal/db"
	"github.com/dlddu/pocket-aide/backend/internal/devicetokens"
	"github.com/dlddu/pocket-aide/backend/internal/excludedrepos"
	"github.com/dlddu/pocket-aide/backend/internal/externalnotify"
	"github.com/dlddu/pocket-aide/backend/internal/fcm"
	"github.com/dlddu/pocket-aide/backend/internal/githubwebhook"
	"github.com/dlddu/pocket-aide/backend/internal/handlers"
	"github.com/dlddu/pocket-aide/backend/internal/k8sauth"
	"github.com/dlddu/pocket-aide/backend/internal/mail"
	"github.com/dlddu/pocket-aide/backend/internal/notificationhistory"
	"github.com/dlddu/pocket-aide/backend/internal/notificationsettings"
	"github.com/dlddu/pocket-aide/backend/internal/push"
	"github.com/dlddu/pocket-aide/backend/internal/routines"
	"github.com/dlddu/pocket-aide/backend/internal/scratchpad"
	"github.com/dlddu/pocket-aide/backend/internal/sessions"
	"github.com/dlddu/pocket-aide/backend/internal/telemetry"
	"github.com/dlddu/pocket-aide/backend/internal/todos"
)

func main() {
	cfg := loadConfig()

	shutdownTracing, err := telemetry.Setup(context.Background(), "pocket-aide")
	if err != nil {
		log.Printf("tracing setup failed; continuing without traces: %v", err)
	} else if telemetry.Enabled() {
		log.Printf("tracing enabled")
	}

	conn, err := db.Open(cfg.DatabasePath)
	if err != nil {
		log.Fatalf("db open: %v", err)
	}
	defer func() { _ = conn.Close() }()

	bootstrapCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	verifier, err := auth.NewVerifier(bootstrapCtx, cfg.OIDCIssuer, cfg.OIDCAudience)
	if err != nil {
		log.Fatalf("oidc verifier: %v", err)
	}

	authCfg := handlers.AuthConfig{
		Issuer:      cfg.OIDCIssuer,
		ClientID:    cfg.OIDCClientID,
		RedirectURI: cfg.OIDCRedirectURI,
		Audience:    cfg.OIDCAudience,
	}

	r := chi.NewRouter()
	r.Use(telemetry.ChiRouteName)
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(loggerSkipping("/healthz"))

	r.Get("/healthz", handlers.Health(conn))
	r.Get("/api/auth/config", handlers.AuthConfigHandler(authCfg))

	affStore := affirmations.New(conn)
	deviceStore := devicetokens.New(conn)
	excludedStore := excludedrepos.New(conn)
	historyStore := notificationhistory.New(conn)
	externalNotificationStore := externalnotify.NewStore(conn)
	settingsStore := notificationsettings.New(conn)
	todoStore := todos.New(conn)
	scratchStore := scratchpad.New(conn)
	routineStore := routines.New(conn)
	// Approvals arrive from sessions of every tenant, so their session-name
	// lookup stays on the operator view; a tenant client would 404 them.
	operatorPlatform := sessions.NewClient(cfg.SessionPlatformURL)
	sessionsPlatform, err := tenantPlatformClient(cfg.SessionPlatformURL, cfg.SessionsServiceAccount, inClusterPlatformTokens)
	if err != nil {
		log.Fatalf("sessions tab session platform tokens: %v", err)
	}
	approvalStore := approvals.New(conn)
	commitStatusStore := commitstatus.New(conn)
	// One App for both directions: the credential that writes an approved status
	// is the credential that reads what a pull request's head still needs, and a
	// second client would be a second place for the key to be configured wrong.
	// Both stay nil interfaces when the App is not configured, so the routes
	// answer "this server cannot tell" rather than "nothing is needed".
	var (
		commitStatusWriter   commitstatus.Writer
		commitStatusReviewer commitstatus.Reviewer
	)
	if app := commitStatusApp(cfg); app != nil {
		commitStatusWriter, commitStatusReviewer = app, app
	}
	commitStatusDecider := commitstatus.NewDecider(commitStatusStore, commitStatusWriter)
	chatStore := chat.New(conn)
	chatPlatform, err := tenantPlatformClient(cfg.SessionPlatformURL, cfg.ChatServiceAccount, inClusterPlatformTokens)
	if err != nil {
		log.Fatalf("chat session platform tokens: %v", err)
	}
	chatAttachments := chat.NewAttachments(conn, cfg.DatabasePath)
	chatEngine := chat.NewEngine(chatStore, chatPlatform, slog.Default()).WithAttachments(chatAttachments)
	chatPresence := chat.NewPresence()
	// Process memory beside presence, for the same reason: these are minutes-old
	// notes about one gesture, read by their owner while a fault is being
	// chased, and worth nothing after a restart.
	chatDiagnostics := chat.NewDiagnostics()
	appUpdates := appupdate.New(conn)
	appReleaseFiles := appupdate.NewFiles(cfg.DatabasePath)
	r.Put("/api/app-releases/{version}", handlers.PublishAppRelease(appUpdates, appReleaseFiles,
		auth.NewReleasePublisher(auth.GitHubActionsKeys(context.Background()))))

	var apnsClient *apns.Client
	if cfg.PRMonitorEnabled && !cfg.APNSDisabled {
		apnsClient, err = apns.New(
			cfg.APNSKeyID, cfg.APNSTeamID, cfg.APNSBundleID,
			[]byte(cfg.APNSAuthKeyP8), cfg.APNSUseProduction,
		)
		if err != nil {
			log.Fatalf("apns: %v", err)
		}
		if cfg.APNSHost != "" {
			log.Printf("pr-monitor: APNs pushes go to %s (APNS_HOST)", cfg.APNSHost)
			apnsClient = apnsClient.WithHost(cfg.APNSHost)
		}
	}
	var fcmClient *fcm.Client
	if cfg.FCMServiceAccountJSON != "" {
		fcmClient, err = fcm.New([]byte(cfg.FCMServiceAccountJSON))
		if err != nil {
			log.Fatalf("fcm: %v", err)
		}
		fcmClient = fcmClient.WithChannels(map[string]string{
			approvalpush.Category:     fcm.ChannelApproval,
			commitstatuspush.Category: fcm.ChannelApproval,
		}).WithDataOnly(approvalpush.Category, commitstatuspush.Category, externalnotify.Category)
		if cfg.FCMHost != "" {
			log.Printf("fcm: pushes go to %s (FCM_HOST)", cfg.FCMHost)
			fcmClient = fcmClient.WithEndpoint(cfg.FCMHost)
		}
		log.Printf("fcm: enabled for project %s", fcmClient.ProjectID())
	}
	var mailService *mail.Service
	if cfg.MailEncryptionKey != "" {
		mailCipher, err := mail.NewCipher(cfg.MailEncryptionKeyVersion, cfg.MailEncryptionKey)
		if err != nil {
			log.Fatalf("mail: %v", err)
		}
		mailService = &mail.Service{Store: mail.NewStore(conn, mailCipher), IMAP: &mail.Client{}}
		log.Printf("mail: enabled (key version %s)", cfg.MailEncryptionKeyVersion)
	} else {
		log.Printf("mail: disabled (MAIL_ENCRYPTION_KEY not set)")
	}
	var pushRouter *push.Router
	var approvalPusher handlers.ApprovalPusher
	var commitStatusPusher handlers.CommitStatusPusher
	var notificationSender handlers.NotificationSender
	if apnsClient != nil || fcmClient != nil {
		pushRouter = push.New(apnsClient, fcmClient)
		approvalPusher = approvalpush.New(pushRouter, deviceStore)
		commitStatusPusher = commitstatuspush.New(pushRouter, deviceStore)
		notificationSender = externalnotify.New(pushRouter, deviceStore)
	}

	r.Group(func(p chi.Router) {
		p.Use(auth.Middleware(verifier, conn))
		p.Get("/api/me", handlers.Me())
		p.Get("/api/affirmations", handlers.ListAffirmations(affStore))
		p.Post("/api/affirmations", handlers.CreateAffirmation(affStore))
		p.Patch("/api/affirmations/{id}", handlers.UpdateAffirmation(affStore))
		p.Delete("/api/affirmations/{id}", handlers.DeleteAffirmation(affStore))
		p.Post("/api/device-tokens", handlers.RegisterDeviceToken(deviceStore))
		if mailService != nil {
			p.Get("/api/mail/accounts", handlers.ListMailAccounts(mailService))
			p.Post("/api/mail/accounts", handlers.ConnectMailAccount(mailService))
			p.Put("/api/mail/accounts/{id}/password", handlers.ReconnectMailAccount(mailService))
			p.Delete("/api/mail/accounts/{id}", handlers.DisconnectMailAccount(mailService))
			p.Get("/api/mail/messages", handlers.ListMailMessages(mailService))
		} else {
			p.Handle("/api/mail/*", handlers.MailDisabled())
		}
		p.Get("/api/excluded-repos", handlers.ListExcludedRepos(excludedStore))
		p.Post("/api/excluded-repos", handlers.AddExcludedRepo(excludedStore))
		p.Delete("/api/excluded-repos/{id}", handlers.DeleteExcludedRepo(excludedStore))
		p.Get("/api/notification-history", handlers.ListNotificationHistory(historyStore))
		p.Post("/api/notification-history/{id}/ack", handlers.AcknowledgeNotification(historyStore))
		p.Get("/api/external-notifications", handlers.ListExternalNotifications(externalNotificationStore))
		p.Get("/api/external-notifications/{id}", handlers.GetExternalNotification(externalNotificationStore))
		p.Post("/api/external-notifications/read-all", handlers.MarkAllExternalNotificationsRead(externalNotificationStore))
		p.Post("/api/external-notifications/{id}/read", handlers.MarkExternalNotificationRead(externalNotificationStore))
		p.Get("/api/notification-settings", handlers.GetNotificationSettings(settingsStore))
		p.Patch("/api/notification-settings", handlers.UpdateNotificationSettings(settingsStore))
		p.Get("/api/todos/{area}", handlers.ListTodos(todoStore))
		p.Post("/api/todos/{area}", handlers.CreateTodo(todoStore))
		p.Patch("/api/todos/{area}/{id}", handlers.UpdateTodo(todoStore))
		p.Delete("/api/todos/{area}/{id}", handlers.DeleteTodo(todoStore))
		p.Get("/api/scratchpad", handlers.ListScratchpad(scratchStore))
		p.Post("/api/scratchpad", handlers.CreateScratchpadItem(scratchStore))
		p.Delete("/api/scratchpad/{id}", handlers.DeleteScratchpadItem(scratchStore))
		p.Post("/api/scratchpad/{id}/move", handlers.MoveScratchpadItem(scratchStore, todoStore, affStore, routineStore))
		p.Get("/api/routines", handlers.ListRoutines(routineStore))
		p.Post("/api/routines", handlers.CreateRoutine(routineStore))
		p.Delete("/api/routines/{id}", handlers.DeleteRoutine(routineStore))
		p.Post("/api/routines/{id}/steps", handlers.AddRoutineStep(routineStore))
		p.Delete("/api/routines/{id}/steps/{stepID}", handlers.DeleteRoutineStep(routineStore))
		p.Get("/api/routines/days/{day}", handlers.ListRoutineDay(routineStore))
		p.Patch("/api/routines/{id}/days/{day}/steps/{stepID}", handlers.SetRoutineStepCheck(routineStore))
		p.Get("/api/routines/{id}/history/{day}", handlers.RoutineHistory(routineStore))
		p.Get("/api/chat", handlers.GetChat(chatStore, chatEngine, chatPresence))
		p.Get("/api/chat/tasks", handlers.GetChatTasks(chatEngine))
		p.Get("/api/chat/messages", handlers.GetChatMessages(chatStore))
		p.Post("/api/chat/messages", handlers.SendChatMessage(chatStore, chatEngine))
		p.Post("/api/chat/attachments", handlers.PostChatAttachment(chatStore, chatEngine))
		p.Delete("/api/chat/attachments/{id}", handlers.DeleteChatAttachment(chatStore, chatEngine))
		p.Delete("/api/chat/queue", handlers.CancelQueuedChatMessage(chatEngine))
		p.Post("/api/chat/tasks/{taskID}/review-answers", handlers.PostChatTaskReviewAnswer(chatEngine))
		p.Get("/api/chat/tasks/{taskID}/turns", handlers.GetChatTaskTurns(chatEngine))
		p.Get("/api/chat/tasks/{taskID}/materials", handlers.GetChatTaskMaterials(chatEngine, historyStore))
		p.Get("/api/chat/tasks/{taskID}/manual-approval",
			handlers.GetChatTaskManualApproval(chatEngine, commitStatusReviewer, commitStatusStore))
		p.Post("/api/chat/tasks/{taskID}/manual-approval-requests",
			handlers.PostChatTaskManualApprovalRequest(chatEngine, commitStatusReviewer, commitStatusStore, approvalStore))
		p.Post("/api/chat/tasks/{taskID}/manual-approval-requests/{requestID}/approve",
			handlers.ApproveChatTaskManualApprovalRequest(chatEngine, commitStatusReviewer, commitStatusDecider))
		p.Post("/api/chat/tasks/{taskID}/manual-approval-requests/{requestID}/reject",
			handlers.RejectChatTaskManualApprovalRequest(chatEngine, commitStatusReviewer, commitStatusDecider))
		// Where the separate monitor stands, and one of its turns. The first is
		// passive like the task reads beside it; the second reads the monitor's
		// own conversation and so is a person's explicit gesture, never
		// something the panel pulls while it is on screen.
		p.Get("/api/chat/monitor", handlers.GetChatMonitor(chatEngine))
		// The monitor's regular round — whether it is coming back, and the
		// switch for it (platform AC-P5). The switch changes a schedule, not a
		// conversation: it queues the monitor nothing.
		p.Put("/api/chat/monitor/round", handlers.PutChatMonitorRound(chatEngine))
		p.Get("/api/chat/monitor/turns/{receipt}", handlers.GetChatMonitorTurn(chatEngine))
		// Which of this person's own recent requests the session is running, and
		// an intent to wind down the one of them they name (AC12). The intent is
		// its own route rather than a send: a send goes on the queue when the
		// turn will not take it, which for "stop this one" would deliver an
		// instruction to stop to whatever runs next.
		p.Get("/api/chat/requests", handlers.GetChatRequests(chatEngine))
		p.Post("/api/chat/requests/{messageID}/stop", handlers.PostChatStopRequest(chatEngine))
		p.Post("/api/chat/refresh-plugins", handlers.RefreshChatPlugins(chatEngine))
		p.Post("/api/chat/archive", handlers.ArchiveChatSession(chatEngine))
		p.Post("/api/chat/diagnostics", handlers.PostChatDiagnostics(chatDiagnostics))
		p.Delete("/api/chat/diagnostics", handlers.DeleteChatDiagnostics(chatDiagnostics))
		p.Put("/api/app-update/installation", handlers.ReportAppInstallation(appUpdates))
		p.Post("/api/app-update/requests", handlers.StartAppUpdate(appUpdates))
		p.Post("/api/app-update/requests/{id}/progress", handlers.AdvanceAppUpdate(appUpdates))
		p.Get("/api/app-update/releases/{version}/apk", handlers.DownloadAppRelease(appUpdates, appReleaseFiles))
		p.Get("/api/sessions/config", handlers.SessionConfig(sessionsPlatform))
		p.Get("/api/sessions", handlers.ListSessions(sessionsPlatform))
		p.Post("/api/sessions", handlers.CreateSession(sessionsPlatform))
		p.Get("/api/sessions/{id}", handlers.GetSession(sessionsPlatform))
		p.Delete("/api/sessions/{id}", handlers.DeleteSession(sessionsPlatform))
		p.Post("/api/sessions/{id}/read", handlers.ReadSession(sessionsPlatform))
		p.Post("/api/sessions/{id}/write", handlers.WriteSession(sessionsPlatform))
		p.Post("/api/sessions/{id}/switch", handlers.SwitchSession(sessionsPlatform))
		p.Post("/api/sessions/{id}/snapshot", handlers.SnapshotSession(sessionsPlatform))
		p.Get("/api/approval-keys", handlers.ListApprovalKeys(approvalStore))
		p.Post("/api/approval-keys", handlers.IssueApprovalKey(approvalStore))
		p.Post("/api/approval-keys/{id}/revoke", handlers.RevokeApprovalKey(approvalStore))
		p.Get("/api/approval-settings", handlers.GetApprovalSettings(approvalStore))
		p.Patch("/api/approval-settings", handlers.UpdateApprovalSettings(approvalStore))
		p.Get("/api/approvals", handlers.ListPendingApprovals(approvalStore))
		p.Get("/api/approvals/history", handlers.ListApprovalHistory(approvalStore))
		p.Get("/api/approvals/{id}", handlers.GetApproval(approvalStore))
		p.Post("/api/approvals/{id}/approve", handlers.DecideApproval(approvalStore, approvals.DecisionApprove))
		p.Post("/api/approvals/{id}/reject", handlers.DecideApproval(approvalStore, approvals.DecisionReject))
		p.Get("/api/commit-status-requests", handlers.ListCommitStatusRequests(commitStatusStore))
		p.Get("/api/commit-status-requests/{id}", handlers.GetCommitStatusRequest(commitStatusStore))
		p.Post("/api/commit-status-requests/{id}/approve", handlers.ApproveCommitStatusRequest(commitStatusDecider))
		p.Post("/api/commit-status-requests/{id}/reject", handlers.RejectCommitStatusRequest(commitStatusDecider))
	})

	var reviewer handlers.TokenReviewer
	if cfg.K8SCallerAuth {
		rv, err := k8sauth.InCluster(cfg.K8STokenAudience, cfg.K8STokenIssuer)
		if err != nil {
			log.Fatalf("k8s caller auth: %v", err)
		}
		reviewer = rv
	}
	r.Group(func(x chi.Router) {
		x.Use(handlers.CallerKeyMiddleware(approvalStore, reviewer))
		x.Post("/api/external/approvals", handlers.CreateExternalApproval(approvalStore, approvalPusher, operatorPlatform))
		x.Get("/api/external/approvals/{id}", handlers.GetExternalApproval(approvalStore))
		x.Post("/api/external/notifications", handlers.CreateExternalNotification(notificationSender, externalNotificationStore))
		x.Post("/api/external/commit-status-requests", handlers.CreateExternalCommitStatusRequest(commitStatusStore, commitStatusPusher, operatorPlatform))
		x.Get("/api/external/chat-presence", handlers.GetExternalChatPresence(chatPresence))
		x.Get("/api/external/chat-diagnostics", handlers.GetExternalChatDiagnostics(chatDiagnostics))
		x.Get("/api/external/app-updates", handlers.ListExternalAppUpdates(appUpdates))
		x.Post("/api/external/app-updates", handlers.StartExternalAppUpdate(appUpdates))
		x.Get("/api/external/app-updates/{id}", handlers.GetExternalAppUpdate(appUpdates))
	})

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           telemetry.Handler(r, "/healthz"),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("pocket-aide listening on :%s (issuer=%s)", cfg.Port, cfg.OIDCIssuer)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	consumerCtx, cancelConsumer := context.WithCancel(context.Background())
	defer cancelConsumer()
	if cfg.PRMonitorEnabled {
		if cfg.APNSDisabled {
			log.Printf("pr-monitor: APNs push disabled (APNS_DISABLED=true); history is still recorded")
		}
		dispatch := func(ctx context.Context, evt githubwebhook.WorkflowRunEvent) error {
			// Looked up outside InsertBatchTx so the transaction holds
			// SQLite's write lock only for the inserts.
			userIDs, err := excludedStore.ListUserIDsExcluding(ctx, evt.Repo)
			if err != nil {
				return fmt.Errorf("list matched users: %w", err)
			}
			if len(userIDs) == 0 {
				log.Printf("githubwebhook: no matched users for repo=%s", evt.Repo)
				return nil
			}

			// PRD-10 AC11: history must be persisted before any push goes out.
			historyEvt := notificationhistory.Event{
				RepoFullName: evt.Repo,
				PRNumber:     evt.PRNumber,
				PRTitle:      evt.PRTitle,
				PRURL:        evt.PRURL,
				CommitURL:    evt.CommitURL,
				RunURL:       evt.HTMLURL,
				WorkflowName: evt.WorkflowName,
				HeadBranch:   evt.HeadBranch,
				HeadSHA:      evt.HeadSHA,
				Conclusion:   evt.Conclusion,
			}
			ids, err := historyStore.InsertBatchTx(ctx, userIDs, historyEvt)
			if err != nil {
				// Returning error makes handleMessage skip DeleteMessage —
				// SQS redelivers after VisibilityTimeout.
				return fmt.Errorf("persist history: %w", err)
			}
			if pushRouter == nil {
				return nil
			}

			if !shouldPush(evt) {
				log.Printf("githubwebhook: history-only (start event) repo=%s workflow=%s", evt.Repo, evt.WorkflowName)
				return nil
			}

			// Push failures are logged, not returned: the history rows are
			// already committed, so an SQS redelivery would insert them again.
			title, body := formatPushText(evt)
			for i, uid := range userIDs {
				settings, err := settingsStore.Get(ctx, uid)
				if err != nil {
					log.Printf("push: notification settings for user=%d: %v", uid, err)
					continue
				}
				if !settings.AllowsPush(evt.Conclusion) {
					continue
				}
				devices, err := deviceStore.ListByUserID(ctx, uid)
				if err != nil {
					log.Printf("push: list tokens for user=%d: %v", uid, err)
					continue
				}
				for _, d := range devices {
					data := map[string]any{"event_id": ids[i]}
					if err := pushRouter.SendWithData(ctx, d, title, body, data); err != nil && !errors.Is(err, push.ErrPlatformDisabled) {
						log.Printf("push send user=%d platform=%s token=%s…: %v", uid, d.Platform, safePrefix(d.Token), err)
					}
				}
			}
			return nil
		}
		consumer, err := githubwebhook.New(consumerCtx, cfg.SQSQueueURL, cfg.AWSRoleARN, dispatch)
		if err != nil {
			log.Fatalf("sqs consumer: %v", err)
		}
		go consumer.Run(consumerCtx)
	} else {
		log.Printf("pr-monitor: disabled (SQS_QUEUE_URL not set)")
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	log.Println("shutting down")
	cancelConsumer()
	shutdownCtx, sc := context.WithTimeout(context.Background(), 10*time.Second)
	defer sc()
	_ = srv.Shutdown(shutdownCtx)
	if err := shutdownTracing(shutdownCtx); err != nil {
		log.Printf("tracing shutdown: %v", err)
	}
}

type config struct {
	Port            string
	DatabasePath    string
	OIDCIssuer      string
	OIDCAudience    string
	OIDCClientID    string
	OIDCRedirectURI string

	SessionPlatformURL string

	// ChatServiceAccount is the ServiceAccount (in this pod's namespace) whose
	// TokenRequest token the chat tab presents to session-platform, so its
	// codex sessions belong to that account's tenant. Empty: no token, and the
	// platform treats the chat tab as the operator (previews).
	ChatServiceAccount string
	// SessionsServiceAccount is the same for the sessions tab, whose tenant it
	// shares with the K3s MCP session tools.
	SessionsServiceAccount string

	PRMonitorEnabled  bool
	SQSQueueURL       string
	AWSRoleARN        string
	APNSKeyID         string
	APNSTeamID        string
	APNSBundleID      string
	APNSAuthKeyP8     string
	APNSUseProduction bool
	APNSHost          string
	// APNSDisabled keeps the consumer and history writes on but skips the
	// push fan-out, so the E2E backend can run the pipeline without Apple
	// credentials (docs/e2e-mocking-policy.md).
	APNSDisabled bool

	FCMServiceAccountJSON string
	FCMHost               string

	MailEncryptionKey        string
	MailEncryptionKeyVersion string

	K8SCallerAuth    bool
	K8STokenAudience string
	K8STokenIssuer   string

	GitHubAppClientID   string
	GitHubAppPrivateKey string
	GitHubAPIURL        string
}

func loadConfig() config {
	c := config{
		Port:            envOr("PORT", "8080"),
		DatabasePath:    envOr("DATABASE_PATH", "/data/pocket-aide.db"),
		OIDCIssuer:      mustEnv("OIDC_ISSUER"),
		OIDCAudience:    mustEnv("OIDC_AUDIENCE"),
		OIDCClientID:    mustEnv("OIDC_CLIENT_ID"),
		OIDCRedirectURI: mustEnv("OIDC_REDIRECT_URI"),
		SQSQueueURL:     os.Getenv("SQS_QUEUE_URL"),

		SessionPlatformURL: envOr("SESSION_PLATFORM_URL", sessions.DefaultPlatformURL),

		ChatServiceAccount:     os.Getenv("CHAT_SESSION_PLATFORM_SERVICE_ACCOUNT"),
		SessionsServiceAccount: os.Getenv("SESSIONS_SESSION_PLATFORM_SERVICE_ACCOUNT"),

		FCMServiceAccountJSON: os.Getenv("FCM_SERVICE_ACCOUNT_JSON"),
		FCMHost:               os.Getenv("FCM_HOST"),

		MailEncryptionKey:        os.Getenv("MAIL_ENCRYPTION_KEY"),
		MailEncryptionKeyVersion: envOr("MAIL_ENCRYPTION_KEY_VERSION", "1"),

		K8SCallerAuth:    os.Getenv("K8S_CALLER_AUTH") == "true",
		K8STokenAudience: envOr("K8S_TOKEN_AUDIENCE", "pocket-aide"),
		K8STokenIssuer:   os.Getenv("K8S_TOKEN_ISSUER"),

		GitHubAppClientID:   os.Getenv("GITHUB_APP_CLIENT_ID"),
		GitHubAppPrivateKey: os.Getenv("GITHUB_APP_PRIVATE_KEY"),
		GitHubAPIURL:        os.Getenv("GITHUB_API_URL"),
	}
	if c.SQSQueueURL != "" {
		c.PRMonitorEnabled = true
		c.AWSRoleARN = os.Getenv("AWS_ROLE_ARN")
		c.APNSDisabled = os.Getenv("APNS_DISABLED") == "true"
		if !c.APNSDisabled {
			c.APNSKeyID = mustEnv("APNS_KEY_ID")
			c.APNSTeamID = mustEnv("APNS_TEAM_ID")
			c.APNSBundleID = mustEnv("APNS_BUNDLE_ID")
			c.APNSAuthKeyP8 = mustEnv("APNS_AUTH_KEY_P8")
			c.APNSUseProduction = envOr("APNS_USE_PRODUCTION", "false") == "true"
			c.APNSHost = os.Getenv("APNS_HOST")
		}
	}
	return c
}

func commitStatusApp(cfg config) *commitstatus.App {
	if cfg.GitHubAppClientID == "" || cfg.GitHubAppPrivateKey == "" {
		log.Printf("commit status requests: approvals cannot write (GITHUB_APP_CLIENT_ID / GITHUB_APP_PRIVATE_KEY not set)")
		return nil
	}
	app, err := commitstatus.NewApp(cfg.GitHubAppClientID, []byte(cfg.GitHubAppPrivateKey), cfg.GitHubAPIURL)
	if err != nil {
		log.Fatalf("commit status github app: %v", err)
	}
	log.Printf("commit status requests: approvals write as GitHub App %s", cfg.GitHubAppClientID)
	return app
}

func tenantPlatformClient(baseURL, account string, tokensFor func(string) (sessions.TokenSource, error)) (*sessions.Client, error) {
	client := sessions.NewClient(baseURL)
	if account == "" {
		return client, nil
	}
	tokens, err := tokensFor(account)
	if err != nil {
		return nil, err
	}
	return client.WithTokens(tokens), nil
}

func inClusterPlatformTokens(account string) (sessions.TokenSource, error) {
	api, err := k8sauth.InClusterAPIServer()
	if err != nil {
		return nil, err
	}
	namespace, err := k8sauth.InClusterNamespace()
	if err != nil {
		return nil, err
	}
	return sessions.NewServiceAccountTokens(api, namespace, account, sessions.PlatformAudience), nil
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func mustEnv(k string) string {
	v := os.Getenv(k)
	if v == "" {
		log.Fatalf("required env var %s is not set", k)
	}
	return v
}

func shouldPush(evt githubwebhook.WorkflowRunEvent) bool {
	return evt.Completed
}

// safePrefix returns the first 8 chars of a token (or fewer) so log lines can
// identify devices without leaking the full token.
func safePrefix(t string) string {
	if len(t) <= 8 {
		return t
	}
	return t[:8]
}

// The PR-less fallback is not an edge case: GitHub leaves
// workflow_run.pull_requests empty for runs triggered by a direct push (e.g. main).
func formatPushText(evt githubwebhook.WorkflowRunEvent) (title, body string) {
	verdict := "CI " + evt.Conclusion
	switch evt.Conclusion {
	case "success":
		verdict = "CI 통과"
	case "failure":
		verdict = "CI 실패"
	case "queued", "requested", "in_progress", "pending", "waiting":
		verdict = "CI 시작"
	}
	if evt.PRNumber > 0 {
		title = fmt.Sprintf("%s — %s #%d", verdict, evt.Repo, evt.PRNumber)
		if evt.PRTitle != "" {
			body = evt.PRTitle
		} else {
			body = fmt.Sprintf("%s on %s", evt.WorkflowName, evt.HeadBranch)
		}
		return
	}
	title = fmt.Sprintf("%s — %s", evt.Repo, evt.Conclusion)
	body = fmt.Sprintf("%s on %s", evt.WorkflowName, evt.HeadBranch)
	return
}

// Registered at the router root, not on a route group, so unmatched (404)
// requests are still logged.
func loggerSkipping(paths ...string) func(http.Handler) http.Handler {
	skip := make(map[string]struct{}, len(paths))
	for _, p := range paths {
		skip[p] = struct{}{}
	}
	return func(next http.Handler) http.Handler {
		logged := middleware.Logger(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, ok := skip[r.URL.Path]; ok {
				next.ServeHTTP(w, r)
				return
			}
			logged.ServeHTTP(w, r)
		})
	}
}
