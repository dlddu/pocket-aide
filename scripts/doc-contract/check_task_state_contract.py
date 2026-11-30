#!/usr/bin/env python3
"""작업 상태도가 가르치는 전이가 실제 계약과 같은지 본다.

`review` 를 떠나는 길은 하나다 — 사용자가 선택지를 고르거나 요청을 직접 써서
**제출**하고, 플랫폼이 그 요청을 저장한 같은 커밋에서 `planned` 로 적는 것
(플랫폼 AC-N7 6번). 외부에서 승인·수락·보류가 확인되는 것만으로는 상태가
움직이지 않는다 — 그것은 `review` 에 머무는 일이다.

도표는 사람이 계약을 배우는 자리이므로, 설명이 맞아도 간선이 틀리면 틀린 것을
가르친다. 이 게이트는 문서에 **커밋된** Markdown 을 입력으로 읽어 그 간선을
구문으로 판정한다 — 합성 문자열도, 파일이 없을 때의 건너뛰기도 없다.
"""
import re
import sys

DOC = "docs/product/test-ai-chat.md"
# 작업 상태도는 이 상태들을 선언한 블록이다 — 제목 문구가 아니라 선언으로 고른다.
TASK_STATES = {"planned", "running", "review", "completed"}
REVIEW = "review"
# review 를 떠나 다른 상태로 가는 길의 전부. self loop 는 따로 센다.
ALLOWED_EXITS = {"planned"}
# 제출 없이 상태가 움직인다고 가르치는 말. 간선 라벨에 있으면 거절한다.
TEACHES_DEPARTURE_WITHOUT_SUBMISSION = ("제출이 없어도", "수락하고", "승인이 다른 곳에서")


def fail(msg):
    print(f"FAIL: {msg}")
    sys.exit(1)


def state_block(text):
    """작업 상태도 블록. 제목 문구는 간선 라벨에도 나오므로 제목으로 고르지
    않는다 — 선언된 상태로 고르고, 그런 블록이 정확히 하나가 아니면 실패다."""
    fence = re.compile(r"^```mermaid\s*$(.*?)^```\s*$", re.S | re.M)
    hits = []
    for m in fence.finditer(text):
        body = m.group(1)
        if TASK_STATES <= aliases(body):
            hits.append((text[: m.start()].count("\n") + 1, body))
    if not hits:
        fail(f"{sorted(TASK_STATES)} 를 선언한 mermaid 상태도가 없다 — 작업 상태도를 찾지 못했다")
    if len(hits) > 1:
        fail(f"작업 상태도로 읽히는 블록이 {len(hits)} 개다(줄 {[h[0] for h in hits]}) — 하나여야 한다")
    print(f"block   : mermaid fence @ line {hits[0][0]}")
    return hits[0][1]


def strip_notes(block):
    """note ... end note 본문은 산문이므로 간선 판정에서 뺀다."""
    return re.sub(r"^\s*note\b.*?^\s*end note\s*$", "", block, flags=re.S | re.M)


def aliases(block):
    """state "라벨" as alias → alias 집합. 라벨에 상태명이 들어 있어도 간선은
    alias 로만 쓰이므로, 간선 양 끝이 선언된 이름인지 이것으로 본다."""
    return set(re.findall(r'^\s*state\s+"[^"]*"\s+as\s+([A-Za-z_][\w]*)\s*$', block, re.M))


def edges(block):
    """`A --> B: 라벨` 을 구문으로 읽는다. %% 주석 줄은 뺀다."""
    out = []
    for raw in block.splitlines():
        line = raw.split("%%", 1)[0].strip()
        if not line:
            continue
        m = re.match(r"^(\[\*\]|[A-Za-z_][\w]*)\s*-->\s*(\[\*\]|[A-Za-z_][\w]*)\s*(?::\s*(.*))?$", line)
        if m:
            out.append((m.group(1), m.group(2), (m.group(3) or "").strip()))
    return out


def main():
    path = sys.argv[1] if len(sys.argv) > 1 else DOC
    try:
        with open(path, encoding="utf-8") as handle:
            text = handle.read()
    except OSError as err:
        fail(f"{path} 를 읽지 못했다: {err}")

    block = strip_notes(state_block(text))
    declared = aliases(block)
    if REVIEW not in declared:
        fail(f"상태도에 `{REVIEW}` 가 선언돼 있지 않다 (선언: {sorted(declared) or '없음'})")

    found = edges(block)
    if not found:
        fail("상태도에서 읽은 간선이 없다 — 블록을 잘못 골랐거나 도표가 비었다")

    outgoing = [e for e in found if e[0] == REVIEW]
    if not outgoing:
        fail(f"`{REVIEW}` 를 떠나는 간선이 없다 — 접수의 길이 사라졌다")

    loops = [e for e in outgoing if e[1] == REVIEW]
    exits = [e for e in outgoing if e[1] != REVIEW]
    exit_set = {e[1] for e in exits}

    print(f"input   : {path}")
    print(f"document: {DOC} (작업 상태도)")
    print(f"declared: {sorted(declared)}")
    print(f"edges   : {len(found)} 개")
    for src, dst, label in outgoing:
        print(f"  {src} --> {dst}: {label[:88]}")
    print(f"self loop: {len(loops)} 개 / exits: {sorted(exit_set) or '없음'}")

    problems = []
    if exit_set != ALLOWED_EXITS:
        problems.append(
            f"`{REVIEW}` 의 범위 밖 출구가 {sorted(exit_set) or '없음'} 다 — "
            f"{sorted(ALLOWED_EXITS)} 뿐이어야 한다. 공식 제출의 접수만 이 상태를 떠난다"
        )
    if not loops:
        problems.append(
            f"`{REVIEW}` --> `{REVIEW}` 가 없다 — 제출 전의 수락·보류가 상태를 "
            "그대로 둔다는 것이 도표에 남아 있어야 한다"
        )
    for src, dst, label in outgoing:
        for phrase in TEACHES_DEPARTURE_WITHOUT_SUBMISSION:
            if phrase in label:
                problems.append(
                    f"`{src}` --> `{dst}` 라벨이 「{phrase}」로 제출 없는 이동을 가르친다"
                )
    for _, dst, label in exits:
        if dst in ALLOWED_EXITS and "제출" not in label:
            problems.append(f"`{REVIEW}` --> `{dst}` 라벨이 제출을 말하지 않는다")

    if problems:
        for p in problems:
            print(f"  - {p}")
        fail(f"{len(problems)}건 — 상태도가 계약과 다른 전이를 가르친다")
    print("PASS: review 를 떠나는 길은 공식 제출의 접수 하나이고, 보류는 제자리다")
    return 0


if __name__ == "__main__":
    sys.exit(main())
