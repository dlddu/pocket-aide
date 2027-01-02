import Foundation
import PocketAideAPI

@MainActor
final class SessionDetailViewModel: ObservableObject {
    @Published private(set) var session: AgentSession
    @Published private(set) var type: AgentSessionWorkloadType?
    @Published private(set) var output = AgentSessionOutput()
    @Published private(set) var displayText = ""
    @Published private(set) var transcript = AgentSessionTranscript()
    @Published private(set) var phase: AgentSessionResponsePhase = .none
    @Published private(set) var hasLoadedOutput = false
    @Published private(set) var isSending = false
    @Published private(set) var isRestoring = false
    @Published private(set) var isArchiving = false
    @Published private(set) var isDeleting = false
    @Published private(set) var deleted = false
    @Published var error: AgentSessionError?

    static let pollInterval: Duration = .seconds(2)
    static let stateRecheckAfter: TimeInterval = 30

    private let api: APIClient?
    private var lastOutputAt = Date()
    private var lastPollAt: Date?
    private var catalogChecked = false
    private var awaitingThrough: Int?
    // A poll clears only what polls reported. Clearing every error let the next
    // read, two seconds later, wipe a refusal nobody had read yet.
    private var pollError: AgentSessionError?

    init(session: AgentSession, type: AgentSessionWorkloadType?, api: APIClient?) {
        self.session = session
        self.type = type
        self.api = api
    }

    var isTerminal: Bool { type?.input == .terminal }

    var isBusy: Bool { isRestoring || isArchiving || isDeleting }

    var canSend: Bool {
        session.state != .snapshot && !isSending && !isBusy
    }

    var canArchive: Bool { session.state != .snapshot && !isBusy }

    func pollWhileVisible() async {
        while !Task.isCancelled {
            await tick()
            try? await Task.sleep(for: Self.pollInterval)
        }
    }

    func tick() async {
        if type == nil, !catalogChecked, let api {
            catalogChecked = true
            type = (try? await api.agentSessionConfig())?.type(session.workloadType)
        }
        let stale = lastPollAt.map { Date().timeIntervalSince($0) > Self.stateRecheckAfter } ?? true
        lastPollAt = Date()
        if stale {
            await refreshState()
        }
        guard session.state != .snapshot, !isBusy, !deleted else { return }
        await readOutput()
    }

    func refreshState() async {
        guard let api else { return }
        do {
            session = try await api.agentSession(id: session.id)
        } catch {
            reportPollFailure(AgentSessionError(error))
        }
    }

    func readOutput() async {
        guard let api else { return }
        let requested = output.nextOffset
        do {
            var result = try await api.readAgentSession(id: session.id, offset: requested)
            var outcome = output.apply(result, requestedOffset: requested)
            if outcome == .needsFullReread {
                result = try await api.readAgentSession(id: session.id, offset: 0)
                outcome = output.apply(result, requestedOffset: 0)
            }
            if let latest = result.session {
                session = latest
            }
            if outcome == .grew || !hasLoadedOutput {
                displayText = isTerminal ? AgentSessionTerminal.clean(output.text) : output.text
                transcript = isTerminal ? AgentSessionTranscript() : AgentSessionTranscript.parse(output.text)
            }
            let grew = outcome == .grew && hasLoadedOutput
            if grew {
                lastOutputAt = Date()
            }
            if !isTerminal {
                phase = AgentSessionResponsePhase.fromTurns(transcript, awaitingThrough: awaitingThrough)
                    ?? phase.next(outputGrew: grew, secondsSinceLastOutput: Date().timeIntervalSince(lastOutputAt))
            }
            hasLoadedOutput = true
            clearPollFailure()
        } catch {
            let category = AgentSessionError(error)
            reportPollFailure(category)
            if category == .snapshotted || category == .notFound {
                await refreshState()
            }
        }
    }

    private func reportPollFailure(_ category: AgentSessionError) {
        pollError = category
        error = category
    }

    private func clearPollFailure() {
        if error == pollError || error == .unreachable { error = nil }
        pollError = nil
    }

    func send(_ prompt: String) async -> Bool {
        guard let api, canSend else { return false }
        if AgentSessionPrompt.exceedsLimit(prompt) {
            error = .tooLarge
            return false
        }
        isSending = true
        defer { isSending = false }
        do {
            let payload = isTerminal ? AgentSessionTerminal.command(prompt) : prompt
            let result = try await api.writeAgentSession(id: session.id, prompt: payload)
            if let latest = result.session {
                session = latest
            }
            if !isTerminal {
                awaitingThrough = max(awaitingThrough ?? 0, transcript.lastSeq ?? 0) + 1
                phase = .queued
            }
            lastOutputAt = Date()
            error = nil
            return true
        } catch {
            self.error = AgentSessionError(error)
            return false
        }
    }

    func restore() async {
        guard let api, session.state == .snapshot, !isBusy else { return }
        isRestoring = true
        defer { isRestoring = false }
        do {
            session = try await api.restoreAgentSession(id: session.id)
            error = nil
        } catch {
            self.error = AgentSessionError(error)
        }
    }

    func archive() async {
        guard let api, canArchive else { return }
        isArchiving = true
        defer { isArchiving = false }
        do {
            session = try await api.snapshotAgentSession(id: session.id)
            phase = .none
            error = nil
        } catch {
            self.error = AgentSessionError.forSnapshot(error)
        }
    }

    func delete() async {
        guard let api, !isBusy else { return }
        isDeleting = true
        defer { isDeleting = false }
        do {
            try await api.deleteAgentSession(id: session.id)
            deleted = true
        } catch {
            let category = AgentSessionError(error)
            if category == .notFound {
                deleted = true
            } else {
                self.error = category
            }
        }
    }
}
