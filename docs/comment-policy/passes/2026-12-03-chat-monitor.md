# 2026-12-03 — 분리 모니터(요약 줄·패널·회차 기록) 주석 필요성 판정

- **task**: `tbm_pocket-aide-comment-necessity` / `rct_20261128-0001`
- **기준 커밋**: `2ba88b4` (줄 번호는 이 커밋 기준)
- **범위**: 원장 `—` 행 L 4행 248줄 — `android/app/src/androidTest/java/com/dlddu/pocketaide/chat/ChatMonitorPanelRenderTest.kt` 39줄 · `android/app/src/main/java/com/dlddu/pocketaide/chat/ChatMonitor.kt` 123줄 · `android/app/src/main/java/com/dlddu/pocketaide/chat/ChatMonitorLogSheet.kt` 29줄 · `android/app/src/main/java/com/dlddu/pocketaide/chat/ChatMonitorPanel.kt` 57줄.
- **결과**: 제거 8줄 · 유지 240줄(개작 2줄). 비주석 변경은 없다.

## 제거

| `ChatMonitorLogSheet.kt` 24 | 「docs/design-system/tokens.md §6.2 — the chat tab's area, like the panel that opens this.」 | 중복 — 같은 정본은 §6.2 한 곳에만 남기고 「like the panel that opens this」 만 지웠다 (개작) |

| 자리 | 주석 | 불필요 유형 |
| --- | --- | --- |
| `ChatMonitorPanelRenderTest.kt` 41 | 「네 읽기가 한 화면에 함께 있는 모니터. 각 줄이 제 문장을 지키는지 본다.」 | 코드 재진술 — 픽스처의 `paired` 값과 각 단정이 말하는 것 |
| `ChatMonitorPanelRenderTest.kt` 49 | 「재시작으로 넘긴 말이 사라진 건 — 회차가 없으므로 열 기록도 없다.」 | 코드 재진술 — 픽스처의 `lost = true` 값과 뒤 단정이 말하는 것 |
| `ChatMonitorPanelRenderTest.kt` 56 | 「모니터가 9번째 회차로 들고 있는 건 — 이것만 기록이 열린다.」 | 코드 재진술 — 픽스처의 `turn = 9` 값과 뒤 단정이 말하는 것 |

| 자리 | 주석 | 불필요 유형 |
| --- | --- | --- |
| `ChatMonitor.kt` 303 | 「Why one turn's log cannot be shown.」 | 코드 재진술 — 열거 이름 `ChatMonitorLogError` 가 말하는 것 |
| `ChatMonitorPanel.kt` 289 | 「One request handed to the monitor, and what became of it.」 | 코드 재진술 — 컴포저블 이름 `RequestRow` 와 인자 이름이 말하는 것 |
| `ChatMonitorPanel.kt` 368 | 「One turn of this run of the monitor.」 | 코드 재진술 — 컴포저블 이름 `ActivityRow` 가 말하는 것 |
| `ChatMonitorPanel.kt` 391 | 「What one activity row says.」 | 코드 재진술 — 함수 이름 `monitorTurnText` 가 말하는 것 |

## 유지

| 자리 | 주석 | 필요 사유 |
| --- | --- | --- |
| `ChatMonitor.kt` 8 | 파일 머리말 「no separate monitor / not observed / lost with a restart / this run only … the wrong one is the reassuring one」 | 네 가지 읽기(분리 모니터 없음·관측 안 됨·재시작으로 잃음·이번 실행만)가 서로 다른 상태라는 사실 — 지우면 「쉬는 중」처럼 보이는 두 상태를 같은 것으로 그려 사람이 잘못 판단한다 |
| `ChatMonitor.kt` 47 | `ChatMonitorLane.observed` 「Read first: everything else means nothing when this is false.」 | 관측 여부가 다른 모든 값의 선행 조건이라는 사실 — 지우면 관측되지 않은 lane 의 나머지 값을 그대로 믿게 된다 |
| `ChatMonitor.kt` 50 | `ChatMonitorLane.run` 「Two reads naming different runs are how a restart becomes visible from outside」 | 재시작이 밖에서 보이는 유일한 통로가 run 이름이라는 사실 — 지우면 재시작을 감지하지 못한다 |
| `ChatMonitor.kt` 65 | `ChatMonitorRequest.lost`·`unobserved` 「the app does not re-derive them from [outcome]」 | lost·unobserved 가 백엔드가 정해 주는 값이지 앱이 outcome 에서 다시 계산할 값이 아니라는 사실 — 지우면 앱이 더 오래된 플랫폼의 단어를 놓쳐 진행으로 그린다 |
| `ChatMonitor.kt` 77 | `turnEnded` doc 「the lane answered `done`, or no longer holds the receipt … the row stays on the platform's queue only until the next request's sweep removes it」 | turn 이 끝났는지를 lane 의 응답과 영수증 유무로 판정하는 이유와 행이 다음 요청의 정리까지 남아 있다는 사실 — 지우면 끝난 회차가 진행 중으로 보인다 |
| `ChatMonitor.kt` 99 | `thisRunOnly` 「the one thing the app must not do is show this list as the monitor's history」 | 최근 활동 목록이 모니터의 전체 이력이 아니라는 것이 플랫폼이 넘겨주는 값이라는 사실 — 지우면 앱이 이 목록을 이력으로 그린다 |
| `ChatMonitor.kt` 147 | `collected` 「False is 'cannot be determined' … It is not 'the monitor did nothing'」 | 기록되지 않았다는 것과 아무 일도 없었다는 다른 상태라는 사실 — 지우면 확인 불가인 회차를 빈 진행 내역으로 그린다 |
| `ChatMonitor.kt` 158 | `ChatMonitorStep.truncated` 「the monitor's own conversation has it whole」 | 잘린 문장의 전문은 모니터의 대화 쪽에 있다는 사실 — 지우면 잘린 말을 원문처럼 취급한다 |
| `ChatMonitor.kt` 178 | `monitorStepText` doc 「a row that mixed them would put a tool name in the monitor's mouth」 | 도구 단계와 모니터의 말을 같은 종류로 그리지 않는다는 계약 — 지우면 도구 이름이 모니터의 말로 보인다 |
| `ChatMonitor.kt` 195 | `monitorStepsNote` doc 「a turn nobody recorded is not a turn in which nothing happened」 | 기록 안 된 회차와 아무 일도 없던 회차가 다르다는 사실 — 지우면 확인 불가와 무활동이 같은 문장으로 보인다 |
| `ChatMonitor.kt` 212 | `ChatMonitorSummary` doc 「It is a type rather than a formatted string because … deciding between them in the composable would put the decision where no test can reach it」 | 다섯 경우를 타입으로 나눈 이유(판정을 화면 밖 한 곳에 둬 시험이 닿게 한다) — 지우면 문장을 어디서 만들어야 하는지 몰라 화면마다 다르게 그린다 |
| `ChatMonitor.kt` 226 | `Standing` doc 「[ended] is a request whose turn the monitor already took and finished but whose row is still on the platform's queue」 | 진행 중·대기·확인 필요·회차 끝남 네 수의 뜻 — 지우면 회차가 끝났는데도 진행 중으로 센다 |
| `ChatMonitor.kt` 254 | `summary()` 「Left as it is, a turn finished hours ago reads as work still under way」 | 플랫폼이 끝난 회차도 정리 전까지 진행 중으로 세는 사실 — 지우면 몇 시간 전 끝난 회차가 아직 일하는 중으로 보인다 |
| `ChatMonitor.kt` 267 | `turnOf` doc 「matching on anything else would offer a person the log of a different turn」 | 요청과 회차를 잇는 키가 회차 번호라는 사실 — 지우면 다른 회차의 기록을 엶긴다 |
| `ChatMonitor.kt` 291 | `ChatMonitorError.from` 「501 = this session keeps no work records, 409 = it keeps them but is not awake to be read」 | 501·409 가 뜻하는 것의 차이(기록이 없음 vs 읽을 수 없음) — 지우면 「세션이 자고 있음」과 「기록을 남기지 않음」을 같은 문장으로 만든다 |
| `ChatMonitor.kt` 305 | `ChatMonitorLogError.GONE` 「The request it belonged to may well still be owed, so this says the record is gone and never that the work is.」 | 기록이 사라졌다고 그 일이 끝난 것은 아니라는 사실 — 지우면 사라진 기록을 처리 완료로 읽는다 |
| `ChatMonitor.kt` 327 | `chatMonitor` 「A read: it starts nothing.」(개작) | 이 읽기가 모니터를 깨우지 않는다는 사실 — 지우면 화면에 올리는 것만으로 모니터가 시작된다고 믿게 된다 |
| `ChatMonitor.kt` 333 | `chatMonitorLog` doc 「it reaches the monitor's own conversation, which is an access to the session and can wake it. It is called only when a person asks for that one turn」 | 이 읽기는 모니터를 깨울 수 있어 사람이 그 한 회차를 요청할 때만 부른다는 계약 — 지우면 패널만 켜도 모니터가 깨어난다 |
| `ChatMonitorLogSheet.kt` 19 | `LOG_AREA` 「docs/design-system/tokens.md §6.2 — the chat tab's area.」(개작) | 이 화면의 토큰 정본이 저장소 문서 §6.2 라는 사실 — 지우면 값을 정한 근거를 레포 안에서 찾을 곳이 없어진다 |
| `ChatMonitorLogSheet.kt` 26 | `ChatMonitorLogSheet` doc 「A sheet in both layouts, because this is a step out of whatever was being looked at … it does not restate the task」 | 두 폭 모두 시트인 이유와 작업을 다시 말하지 않는 이유 — 지우면 시트를 따로 만들거나 작업 내용을 중복해 그린다 |
| `ChatMonitorLogSheet.kt` 75 | 에러 분기 「A record that is gone stays gone; retrying would only ask the same question again.」 | 사라진 기록에는 재시도 버튼을 두지 않는 이유 — 지우면 되돌릴 수 없는 재시도를 노출한다 |
| `ChatMonitorLogSheet.kt` 98 | 단계 앞 메모 「What the monitor did, before what it finally said.」 | 모니터가 한 일과 마지막 말을 어떤 순서로 놓는다는 표시 결정 — 지우면 순서를 바꿔도 아무도 모른다 |
| `ChatMonitorLogSheet.kt` 117 | 도구 행 「A tool row is drawn quieter than the monitor's own words: the words are what a person reads, the tool is context.」 | 도구 행을 흐리게 그리는 이유(사람이 읽는 것은 모니터의 말) — 지우면 도구 이름과 모니터의 말이 같은 무게로 보인다 |
| `ChatMonitorLogSheet.kt` 149 | `monitorLogStateText` doc 「showing a running turn's words without that would present a snapshot as the monitor's final word」 | 끝나지 않은 회차의 말을 최종 답처럼 보이면 안 된다는 사실 — 지우면 중간 스냅숏을 최종 답으로 그린다 |
| `ChatMonitorPanel.kt` 30 | `MONITOR_AREA` 「There is no mockup for this surface … (user decision, 2026-11-18: build it from the design system and the requirements), so every value here is a token.」 | 이 화면에 목업이 없고 사람이 정한 결정(디자인 시스템과 요구사항으로 만든다)에 따라 모든 값이 토큰이라는 사실 — 지우면 토큰이 아닌 값을 집어넣어도 아무도 몰라 |
| `ChatMonitorPanel.kt` 41 | `ChatMonitorSummaryLine` doc 「It never says the monitor is idle on evidence it does not have」 | 요약 줄이 없는 근거로 쉬는 중이라 말하지 않는다는 계약 — 지우면 관측되지 않은 상태가 한가한 상태로 보인다 |
| `ChatMonitorPanel.kt` 58 | 요약이 null 인 분기 「A line that guessed would be a line that is sometimes wrong for no gain.」 | 첫 답 전에는 아무것도 말하지 않는 이유 — 지우면 없는 값을 임의로 그린다 |
| `ChatMonitorPanel.kt` 98 | `monitorSummaryText` doc 「It is a function so a test can read it without drawing a screen … [error] marks the reading as stale rather than replacing it」 | 문장을 함수로 둔 이유(화면 없이 시험할 수 있다)와 읽기 실패가 마지막 답을 지우지 않는다는 계약 — 지우면 실패한 읽기가 전부 빈 줄로 보인다 |
| `ChatMonitorPanel.kt` 133 | 상태 점 「Unobserved and unpaired are not states of the monitor's work, so they get the muted ink」 | 관측 안 됨·짝 없음이 모니터의 작업 상태가 아니라는 사실 — 지우면 두 상태가 성공·진행 색으로 보인다 |
| `ChatMonitorPanel.kt` 146 | `ChatMonitorPanel` doc 「Every row that has a turn of the monitor behind it opens that turn's log — the one gesture here that reaches the monitor's own conversation. The panel itself reads nothing from it.」 | 패널이 스스로 모니터를 깨우지 않는다는 계약 — 지우면 패널만 열어도 모니터가 시작된다고 믿게 된다 |
| `ChatMonitorPanel.kt` 157 | `listState` 「Held by the caller so the reading position survives the panel closing and a log opening on top of it.」 | 읽기 위치를 호출자가 들고 있는 이유(패널을 닫고 위에 시트를 열어도 위치가 남는다) — 지우면 열 때마다 스크롤 위치가 초기화된다 |
| `ChatMonitorPanel.kt` 265 | `ActivityNote` doc 「it covers this run of the monitor and nothing before it. An empty list after a restart is not a quiet monitor」 | 최근 활동 목록이 이번 실행만이라는 사실을 목록이 스스로 말해야 한다는 계약 — 지우면 재시작 뒤 빈 목록을 조용한 모니터로 읽는다 |
| `ChatMonitorPanel.kt` 323 | 회차 기록 버튼 「Offering the tap without one would open an empty sheet — or worse, somebody else's turn.」 | 회차가 없는 요청에는 기록 버튼을 두지 않는 이유(빈 시트·남의 회차가 열린다) — 지우면 빈 시트를 열어 준다 |
| `ChatMonitorPanel.kt` 338 | `monitorRequestText` doc 「these are the sentences that must not turn a lost prompt or an unasked row into progress」 | 맡긴 요청의 세 읽기(잃어버린 것·물어보지 못한 것·받기만 한 것)의 문장이 진행으로 읽히면 안 된다는 사실 — 지우면 잃어버린 요청이 처리 중으로 보인다 |
| `ChatMonitorPanel.kt` 355 | `monitorRequestText` 분기 순서 「Checked before the turn number: a turn that has ended still carries its number, and 처리하고 있어요 for it was the wrong sentence.」 | ended 를 turn 번호보다 먼저 보아야 하는 분기 순서의 이유 — 지우면 끝난 회차에 처리 중 문장이 붙는다 |
| `ChatMonitorPanel.kt` 430 | `ChatMonitorOutcome` 「Keep in step with the backend.」 | 이 단어들이 백엔드가 보내는 값이고 함께 고쳐야 한다는 계약 — 지우면 앱과 백엔드의 단어가 어긋나도 모른다 |
| `ChatMonitorPanel.kt` 434 | `TURN_ENDED` 「Kept in step with dlddu/session-platform data-plane/cmd/agent/turn_ticket.go (done, absent, expired); any other word still reads as the monitor holding the prompt.」 | 끝난 회차를 알리는 단어가 done·absent·expired 세 개뿐이고 다른 단어는 아직 들고 있다는 뜻인 사실 — 지우면 새 단어가 추가될 때 조용히 잘못 읽는다 |

| 자리 | 주석 | 필요 사유 |
| --- | --- | --- |
| `ChatMonitorPanelRenderTest.kt` 26 | 파일 머리말 「단위 테스트는 문장과 결합을 보지만 … 화면 좌표와 노드 수로만 확인된다」와 「폭은 `ForcedSize` 로 준다(작업 패널 레이아웃 테스트와 같은 이유 — `Modifier.size` 는 에뮬레이터 화면 제약에 눌려 600dp 를 넘지 못한다)」 | 이 화면이 단위 시험으로 못 보는 좌표·노드 수를 그려서 본다는 분담과 `Modifier.size` 가 에뮬레이터 600dp 한계에 걸리므로 `ForcedSize` 를 써야 한다는 시험 규칙 — 지우면 폭이 항상 좁은 창으로 굳어 넓은 창을 못 시험하거나 강제 크기를 빼 버린다 |
| `ChatMonitorPanelRenderTest.kt` 138 | `assertSummaryLineSitsAboveTheConversation` 「폭마다 시험이 따로인 것은 `setContent` 가 시험당 한 번만 불릴 수 있어서다」 | 한 시험에서 `setContent` 가 한 번만 불릴 수 있어서 폭마다 시험을 나눠야 한다는 Compose 시험 제약 — 지우면 한 시험에서 폭을 바꿔 두 번째 폭이 아예 그려지지 않는다 |
| `ChatMonitorPanelRenderTest.kt` 157 | $summary.text 단정 「합치기 전 트리에서 본다 — 합친 트리에는 이 태그의 노드가 없다」 | 열리는 손잡이라 자식 의미가 합쳐져 합친 트리에 태그 노드가 없다는 Compose 의미 합치기 규칙 — 지우면 합친 트리에서 태그를 못 찾아 시험이 조용히 실패한다 |
| `ChatMonitorPanelRenderTest.kt` 163 | 좁은 창 시험 「작업 패널은 좁은 창에 애초에 없다」 | 좁은 창에서 패널이 시트로 오른다는 레이아웃 규칙과 작업 패널이 애초에 없다는 사실 — 지우면 좁은 창의 패널을 옆 칸으로 그릴 수 있다 |
| `ChatMonitorPanelRenderTest.kt` 170 | 좁은 창 폭 단정 「시트는 그 위에 얹힌 것이고 칸을 가르지 않는다」 | 좁은 창에서 시트가 대화 위에 얹힐 뿐 폭을 자르지 않는다는 계약 — 지우면 대화 폭을 반으로 좁히는 회귀를 놓친다 |
| `ChatMonitorPanelRenderTest.kt` 177 | 넓은 창 시험 「작업 패널과 **함께 서지 않는다**」 | 넓은 창에서 오른쪽 칸이 모니터 독자 칸이라는 계약 — 지우면 작업 패널과 나란히 서는 잘못된 레이아웃을 허용한다 |
| `ChatMonitorPanelRenderTest.kt` 190 | 짝 없는 세션 시험 「빈 목록이 아니다」 | 분리 모니터가 없으면 빈 목록이 아니라 그 사실을 말한다는 계약 — 지우면 없는 모니터와 조용한 모니터를 같은 화면으로 그린다 |
| `ChatMonitorPanelRenderTest.kt` 200 | 관측 안 됨 시험 「화면이 그렇게 말하는지는 그려 봐야 알 수 있다 — 이 줄이 이 기능의 요점이다」 | 모니터를 알 수 없을 때는 쉬는 중으로 그리지 않는다는 계약 — 지우면 확인 불가와 유휴를 같은 표시로 그린다 |
| `ChatMonitorPanelRenderTest.kt` 224 | $request.41 단정 「회차를 가진 요청만 그 기록을 연다 — 집어 가지 않은 요청에 그 버튼이 있으면 남의 회차를 열게 된다」 | 맡기지 않은 요청에 회차 버튼을 두면 남의 회차가 열린다는 이유 — 지우면 빈 시트나 다른 회차가 열리는 회귀를 놓친다 |
| `ChatMonitorPanelRenderTest.kt` 234 | 회차 버튼 부재 단정 | 회차가 없는 세 읽기에는 기록 버튼이 없다는 계약 — 지우면 빈 시트를 열어 주는 변경이 통과한다 |
| `ChatMonitorPanelRenderTest.kt` 248 | $activity.scope 단정 「재시작 뒤의 빈 목록이 조용한 모니터로 읽히지 않게 하는 한 줄이다」 | 최근 활동이 이번 실행만이라는 사실을 화면이 스스로 말해야 한다는 계약 — 지우면 재시작 뒤 빈 목록을 조용한 모니터로 읽는다 |
| `ChatMonitorPanelRenderTest.kt` 255 | $turn.8 단정 | 회차 줄도 손잡이라 자식 의미가 합쳐진다는 규칙 — 지우면 합친 트리에서 회차 상태 태그를 못 찾는다 |
| `ChatMonitorPanelRenderTest.kt` 259 | $log 시험 「the sheet is the same surface in both widths … so it is drawn once — at the narrow width, where a sheet over the conversation is the harder case」 | 시트가 두 폭에서 같은 표면이라 한 번만 그리고 좁은 폭(대화 위 시트가 더 어려운 경우)에서 시험한다는 판단 — 지우면 어느 폭을 시험해야 하는지 정해지지 않는다 |
| `ChatMonitorPanelRenderTest.kt` 293 | $log.answer 단정 | 모니터가 한 일 아래에 마지막 말이 놓인다는 순서 결정 — 지우면 답이 한 일 위로 올라와 읽는 순서가 뒤집힌다 |
| `ChatMonitorPanelRenderTest.kt` 296 | $log.state 단정 | 진행 중인 회차가 최종 답으로 보이지 않고 계속 바뀌는 것으로 표시된다는 계약 — 지우면 스냅숏을 최종 답으로 그린다 |
| `ChatMonitorPanelRenderTest.kt` 300 | $기록 없는 회차 시험 「Drawing an empty list here would tell a person a busy turn was a quiet one, which is the whole reason the flag travels」 | 기록 안 된 회차�� 확인 불가로 말하고 단계 줄을 그리지 않는다는 계약 — 지우면 바쁜 회차가 조용한 회차로 읽힌다 |
| `ChatMonitorPanelRenderTest.kt` 321 | $log.answer 단정 | 기록이 없는 회차에서도 남은 말은 보인다는 사실 — 지우면 말까지 사라지는 것으로 처리한다 |
| `ChatMonitorPanelRenderTest.kt` 326 | 초안 보존 시험 | 모니터를 열어도 작성 중인 말은 남는다는 계약 — 지우면 패널이 열릴 때 초안이 지워지는 회귀를 놓친다 |
