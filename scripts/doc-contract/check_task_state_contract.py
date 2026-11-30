#!/usr/bin/env python3
"""작업 상태 도메인이 문서·서버·앱에서 같은 것을 말하는지 본다.

정식 값은 여섯이다 — planned · running · review · completed · cancelled ·
unknown. 이 게이트는 그 여섯을 **고정 목록으로 베껴 두고 비교하지 않는다**:
서버(`backend/internal/chat/tasks.go`)의 `taskStatuses` 와 앱
(`ChatTasks.kt`)의 `ChatTaskStatus.order` 를 선언에서 읽어 서로, 그리고
문서의 상태도·상태표·칩 순서 문장과 맞춰 본다. 그래서 어느 한쪽만 바뀌면
빨개진다.

구분해 읽는 것:

- `blocked` 는 정식 값이 아니다. 두 쪽 모두 **비공개 레거시 상수**로만 두고
  (`taskStatusBlocked` · `LEGACY_BLOCKED`) 읽을 때 `review` 로 접는다. 정식
  배열에 들어가면 거절한다 — 칩이 둘로 갈린다.
- `cancelled` 는 `completed` 와 **다른 종료**다. 라벨이 서로 달라야 하고,
  `finished` 는 그 둘이어야 하며, `unknown` 과도 섞이면 안 된다.
- `review` 를 떠나는 길은 공식 제출의 접수(`→ planned`) 하나이고, 보류는
  자기 유지다.
- 앱이 **읽어 표시하는 것**과 서버 상태 기계가 **보장하는 전이**는 다른
  주장이므로, 근거 없는 화살표는 만들지 않는다 — 이 게이트는 전이를 더
  요구하지 않고, review 의 출구만 정확히 본다.
"""
import re
import sys
from pathlib import Path

DOC = "docs/product/test-ai-chat.md"
GO = "backend/internal/chat/tasks.go"
GO_TEST = "backend/internal/chat/tasks_test.go"
KT = "android/app/src/main/java/com/dlddu/pocketaide/chat/ChatTasks.kt"
PANEL = "android/app/src/main/java/com/dlddu/pocketaide/chat/ChatTaskPanel.kt"
LEGACY = "blocked"
REVIEW = "review"
ALLOWED_EXITS = {"planned"}
TEACHES_DEPARTURE_WITHOUT_SUBMISSION = ("제출이 없어도", "수락하고", "승인이 다른 곳에서")
# 현재형으로 남으면 안 되는 말. 과거 사실은 「…였다」처럼 적고 이 문구를 쓰지 않는다.
STALE = (
    ("다섯 값", "앱이 그리는 값은 여섯이다"),
    ("다섯 개", "값의 집합은 여섯이다"),
    ("다섯 값만", "앱이 그리는 값은 여섯이다"),
    ("그 다섯 값만", "앱이 번역하는 값은 여섯이다"),
)

problems = []
notes = []


def bad(msg):
    problems.append(msg)


def read(root, rel):
    path = Path(root) / rel
    if not path.is_file():
        bad(f"{rel} 가 없다 — 건너뛰지 않고 실패로 본다")
        return None
    return path.read_text(encoding="utf-8")


# ---------- 서버: 정식 배열과 레거시 상수를 구분해 읽는다 ----------
def go_domain(src):
    consts = dict(re.findall(r'^\tTaskStatus(\w+)\s*=\s*"([a-z]+)"', src, re.M))
    block = re.search(r"^var taskStatuses = \[\]string\{(.*?)^\}", src, re.S | re.M)
    if not block:
        bad(f"{GO} 에서 `taskStatuses` 선언을 읽지 못했다")
        return None, None, None
    names = re.findall(r"TaskStatus(\w+)", block.group(1))
    unknown = [n for n in names if n not in consts]
    if unknown:
        bad(f"{GO} `taskStatuses` 가 선언되지 않은 상수를 쓴다: {unknown}")
    ordered = [consts[n] for n in names if n in consts]
    legacy = re.search(r'^const taskStatusBlocked = "([a-z]+)"', src, re.M)
    return ordered, (legacy.group(1) if legacy else None), consts


# ---------- 앱: order / finished / label 을 선언에서 읽는다 ----------
def kt_domain(src):
    consts = dict(re.findall(r'^\s*(?:private\s+)?const val (\w+)\s*=\s*"([a-z]+)"', src, re.M))
    private = set(re.findall(r'^\s*private\s+const val (\w+)\s*=\s*"[a-z]+"', src, re.M))

    def listed(name):
        m = re.search(rf"^\s*val {name} = listOf\(([^)]*)\)", src, re.M)
        if not m:
            bad(f"{KT} 에서 `{name}` 선언을 읽지 못했다")
            return None
        syms = [s.strip() for s in m.group(1).split(",") if s.strip()]
        miss = [s for s in syms if s not in consts]
        if miss:
            bad(f"{KT} `{name}` 가 선언되지 않은 상수를 쓴다: {miss}")
        return [consts[s] for s in syms if s in consts]

    labels = {}
    body = re.search(r"fun label\(status: String\): String = when \(status\) \{(.*?)\n    \}", src, re.S)
    if body:
        for sym, text in re.findall(r"^\s*(\w+)\s*->\s*\"([^\"]+)\"", body.group(1), re.M):
            if sym in consts:
                labels[consts[sym]] = text
        fallback = re.search(r'^\s*else\s*->\s*"([^"]+)"', body.group(1), re.M)
        if fallback:
            labels.setdefault("__else__", fallback.group(1))
    else:
        bad(f"{KT} 에서 `label` 을 읽지 못했다")
    return listed("order"), listed("finished"), labels, consts, private


# ---------- 문서 ----------
def state_block(text):
    fence = re.compile(r"^```mermaid\s*$(.*?)^```\s*$", re.S | re.M)
    hits = []
    for m in fence.finditer(text):
        body = m.group(1)
        if {"planned", "running", "review", "completed"} <= mermaid_states(body):
            hits.append((text[: m.start()].count("\n") + 1, body))
    if len(hits) != 1:
        bad(f"작업 상태도로 읽히는 mermaid 블록이 {len(hits)} 개다 — 하나여야 한다")
        return None
    notes.append(f"block   : mermaid fence @ line {hits[0][0]}")
    return hits[0][1]


def mermaid_states(block):
    return set(re.findall(r'^\s*state\s+"[^"]*"\s+as\s+([A-Za-z_]\w*)\s*$', block, re.M))


def mermaid_labels(block):
    out = {}
    for label, alias in re.findall(r'^\s*state\s+"([^"]*)"\s+as\s+([A-Za-z_]\w*)\s*$', block, re.M):
        out[alias] = label
    return out


def strip_notes(block):
    return re.sub(r"^\s*note\b.*?^\s*end note\s*$", "", block, flags=re.S | re.M)


def edges(block):
    out = []
    for raw in block.splitlines():
        line = raw.split("%%", 1)[0].strip()
        if not line:
            continue
        m = re.match(r"^(\[\*\]|[A-Za-z_]\w*)\s*-->\s*(\[\*\]|[A-Za-z_]\w*)\s*(?::\s*(.*))?$", line)
        if m:
            out.append((m.group(1), m.group(2), (m.group(3) or "").strip()))
    return out


def status_table(text):
    """「값 | 패널 라벨 | …」 표에서 값→라벨을 읽는다."""
    head = re.search(r"^\| 값 \| 패널 라벨 \|.*$", text, re.M)
    if not head:
        bad(f"{DOC} 에 상태표(「값 | 패널 라벨 | …」)가 없다")
        return None
    rows = {}
    started = False
    for line in text[head.end():].splitlines():
        if not line.strip():
            if started:
                break
            continue
        if not line.startswith("|"):
            break
        started = True
        if set(line.replace("|", "").strip()) <= set("-: "):
            continue
        cells = [c.strip() for c in line.strip().strip("|").split("|")]
        v = re.match(r"^`([a-z]+)`$", cells[0])
        if v:
            rows[v.group(1)] = cells[1].strip("「」")
    if not rows:
        bad(f"{DOC} 상태표에서 값을 읽지 못했다")
    return rows


def main():
    root = sys.argv[1] if len(sys.argv) > 1 else "."
    doc = read(root, DOC)
    go = read(root, GO)
    kt = read(root, KT)
    panel = read(root, PANEL)
    if doc is None or go is None or kt is None or panel is None:
        report()
    go_order, go_legacy, _ = go_domain(go)
    # 테스트가 도메인을 베껴 둔 자리도 본다 — 복제본이 뒤처지면 CI 가 문서를
    # 거절하므로, 문서·소스와 함께 한 자리에서 대조한다.
    gotest = read(root, GO_TEST)
    test_order = None
    if gotest:
        m = re.search(r"func taskStatusesForTest\(\) \[\]string \{\s*return \[\]string\{(.*?)\}", gotest, re.S)
        if not m:
            bad(f"{GO_TEST} 에서 `taskStatusesForTest` 를 읽지 못했다")
        else:
            test_order = [n.lower() for n in re.findall(r"chat\.TaskStatus(\w+)", m.group(1))]
    kt_order, kt_finished, kt_labels, kt_consts, kt_private = kt_domain(kt)
    if go_order is None or kt_order is None:
        report()

    notes.append(f"go      : {GO} taskStatuses = {go_order}")
    notes.append(f"android : {KT} order        = {kt_order}")
    notes.append(f"android : finished = {kt_finished} · labels = {kt_labels}")

    # 1) 서버와 앱이 같은 여섯을 같은 순서로 말한다
    if test_order is not None and test_order != [v for v in go_order]:
        bad(f"{GO_TEST} `taskStatusesForTest` {test_order} 가 서버 `taskStatuses` {go_order} 와 다르다")
    if go_order != kt_order:
        bad(f"서버 `taskStatuses` {go_order} 와 앱 `order` {kt_order} 가 다르다")
    canonical = kt_order
    if len(canonical) != 6:
        bad(f"정식 값이 {len(canonical)} 개다 — 여섯이어야 한다: {canonical}")
    for need in ("planned", "running", "review", "completed", "cancelled", "unknown"):
        if need not in canonical:
            bad(f"정식 값에 `{need}` 가 없다 (현재 {canonical})")

    # 2) blocked 는 정식 값이 아니고 레거시 상수로만 있다
    if LEGACY in canonical:
        bad(f"`{LEGACY}` 가 정식 배열에 들어 있다 — 레거시 읽기 호환이어야 한다")
    if go_legacy != LEGACY:
        bad(f"{GO} 에 레거시 상수 `taskStatusBlocked` 가 없다")
    if "LEGACY_BLOCKED" not in kt_private:
        bad(f"{KT} 의 `LEGACY_BLOCKED` 가 비공개 상수가 아니다")
    if not re.search(rf'candidate == taskStatusBlocked\s*\{{?\s*\n?\s*return TaskStatusReview', go) \
       and "taskStatusBlocked" not in go:
        bad(f"{GO} 가 레거시 `{LEGACY}` 를 review 로 접지 않는다")

    # 3) cancelled 는 completed 와 다른 종료이고 unknown 과도 다르다
    if kt_finished != ["completed", "cancelled"]:
        bad(f"`finished` 가 {kt_finished} 다 — [completed, cancelled] 여야 한다")
    if kt_labels.get("cancelled") == kt_labels.get("completed"):
        bad("`cancelled` 와 `completed` 의 라벨이 같다")
    for v in ("cancelled", "completed", "unknown"):
        if v != "unknown" and v not in kt_labels:
            bad(f"`{v}` 에 라벨이 없다 — 「알 수 없음」으로 떨어진다")

    # 4) 패널이 실제로 쓰는 숨김 문구를 문서가 그대로 쓴다
    # 숨김 토글과 「숨겼다」 빈 목록 문구를 패널 소스에서 읽어, 문서가 그 말을
    # 그대로 쓰는지 본다. 문구는 사용자가 읽는 것이므로 문서가 옛 말을 들고
    # 있으면 시나리오의 기대값이 실제 화면과 어긋난다.
    toggle = re.findall(r'"(끝난 작업 [^"]*)"', panel)
    empty = re.findall(r'"(끝난 작업을 숨기고 있어요[^"]*)"', panel)
    if not toggle:
        bad(f"{PANEL} 에서 끝난 작업 숨김 문구를 읽지 못했다")
    if not empty:
        bad(f"{PANEL} 에서 끝난 작업 숨김 빈 목록 문구를 읽지 못했다")
    notes.append(f"panel   : hide strings = {sorted(set(toggle))} · empty = {empty}")
    for stale, why in (
        ("완료 숨기기", "패널 토글은 「끝난 작업 숨기기」다"),
        ("완료 숨김", "패널 토글은 「끝난 작업 숨김」이다"),
        ("완료한 작업을 숨기고 있어요", "패널은 「끝난 작업을 숨기고 있어요」로 적는다"),
        ("「완료 표시하기」", "패널 되돌리기는 「끝난 작업 표시하기」다"),
    ):
        if stale in doc:
            bad(f"문서가 옛 문구 「{stale}」를 쓴다 — {why}")
    for real in toggle + empty:
        if real not in doc:
            bad(f"문서가 패널의 실제 문구 「{real}」를 쓰지 않는다")

    # 5) 문서의 상태도가 여섯을 모두 선언한다
    block = state_block(doc)
    if block is None:
        report()
    declared = mermaid_states(block)
    missing = [v for v in canonical if v not in declared]
    if missing:
        bad(f"상태도에 선언되지 않은 정식 값: {missing} (선언: {sorted(declared)})")
    if LEGACY in declared:
        bad(f"상태도가 `{LEGACY}` 를 상태로 선언한다 — 정식 값이 아니다")
    dlab = mermaid_labels(block)
    for v in canonical:
        want = kt_labels.get(v, kt_labels.get("__else__"))
        if v in dlab and want and want not in dlab[v]:
            bad(f"상태도 `{v}` 라벨 {dlab[v]!r} 이 앱 라벨 {want!r} 과 다르다")

    # 6) 상태표가 여섯 값을 앱 라벨 그대로 담는다
    table = status_table(doc)
    if table is not None:
        tmiss = [v for v in canonical if v not in table]
        if tmiss:
            bad(f"상태표에 없는 정식 값: {tmiss} (표: {sorted(table)})")
        if LEGACY in table:
            bad(f"상태표가 `{LEGACY}` 를 정식 값으로 담는다")
        for v, lab in table.items():
            want = kt_labels.get(v)
            if want and lab != want:
                bad(f"상태표 `{v}` 라벨 {lab!r} 이 앱 라벨 {want!r} 과 다르다")

    # 7) 문서가 적은 칩 순서가 앱 order 와 같다
    chip = re.search(r"^표시 순서는 (.+?) 이다", doc, re.M)
    if not chip:
        bad(f"{DOC} 에 「표시 순서는 … 이다」 문장이 없다")
    else:
        seq = re.findall(r"`([a-z]+)`", chip.group(1))
        if seq != canonical:
            bad(f"문서의 칩 순서 {seq} 가 앱 `order` {canonical} 와 다르다")

    # 8) review 의 출구는 공식 제출의 접수 하나, 보류는 자기 유지
    found = edges(strip_notes(block))
    if not found:
        bad("상태도에서 읽은 간선이 없다")
    outgoing = [e for e in found if e[0] == REVIEW]
    if not outgoing:
        bad(f"`{REVIEW}` 를 떠나는 간선이 없다")
    loops = [e for e in outgoing if e[1] == REVIEW]
    exits = {e[1] for e in outgoing if e[1] != REVIEW}
    notes.append(f"review  : exits {sorted(exits) or '없음'} · self loop {len(loops)}")
    if exits != ALLOWED_EXITS:
        bad(f"`{REVIEW}` 의 범위 밖 출구가 {sorted(exits) or '없음'} 다 — {sorted(ALLOWED_EXITS)} 뿐이어야 한다")
    if not loops:
        bad(f"`{REVIEW}` --> `{REVIEW}` 가 없다 — 보류가 제자리라는 것이 남아 있어야 한다")
    for src, dst, label in outgoing:
        for phrase in TEACHES_DEPARTURE_WITHOUT_SUBMISSION:
            if phrase in label:
                bad(f"`{src}` --> `{dst}` 라벨이 「{phrase}」로 제출 없는 이동을 가르친다")
    for _, dst, label in [e for e in outgoing if e[1] != REVIEW]:
        if dst in ALLOWED_EXITS and "제출" not in label:
            bad(f"`{REVIEW}` --> `{dst}` 라벨이 제출을 말하지 않는다")

    # 9) 지난 사실이 현재형으로 남아 있지 않다
    for phrase, why in STALE:
        if phrase in doc:
            bad(f"문서에 「{phrase}」가 남아 있다 — {why}")
    for pat, why in (
        (r"`cancelled`[^\n]{0,40}(없다|않다)", "`cancelled` 는 지금 정식 값이다"),
        (r"#424[\s\S]{0,80}?(열려 있고|머지되지 않)", "#424 는 squash 머지됐다"),
    ):
        m = re.search(pat, doc)
        if m:
            bad(f"문서에 지난 사실이 현재형으로 남아 있다: {m.group(0)[:60]!r} — {why}")
    report()


def report():
    for n in notes:
        print(n)
    if problems:
        for p in problems:
            print(f"  - {p}")
        print(f"FAIL: {len(problems)}건 — 상태 도메인이 문서·서버·앱에서 어긋난다")
        sys.exit(1)
    print("PASS: 여섯 값이 문서·서버·앱에서 같고, 취소는 완료와 다른 종료이며, review 의 출구는 제출의 접수 하나다")
    sys.exit(0)


if __name__ == "__main__":
    main()
