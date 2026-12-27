---
type: mockup-structure-map
last_updated: 2026-12-27
---

> **2026-11-04 — 안드로이드(Compose) 기준 재작성의 세 번째 슬라이스.** 렌더링 소스가 `android/` 로 옮겨간 뒤에도 이 표는 `ios/**/*.swift` 를 가리켰다.
> 첫 슬라이스(`rct_20261104-0003`)가 `screen-affirmations-priority-edit` 한 화면을, 둘째(`rct_20261104-0004`)가 `screen-affirmations`(다짐 탭 — 목록·빈 상태·불러오는 중 세 프레임)를, 이번 슬라이스(`rct_20261104-0005`)가 `screen-scratchpad`(임시공간 탭 — 목록·빈 상태·불러오는 중·오류 네 프레임)를 안드로이드 기준으로 다시 세웠다.
> 나머지 네 화면(`screen-routines`·`screen-todo-personal`·`screen-todo-work`·`screen-approval`)의 iOS 표는 안드로이드 구현을 판정하지 못하므로 이 파일에서 걷어냈다(옛 판은 git 이력 — `a0381a8` 시점). 화면별로 같은 방식으로 다시 세우는 일이 남은 작업이다.
>
> **2026-11-27 — 안드로이드 기준 재작성의 다섯째 슬라이스.** 이번 슬라이스(`rct_20261106-0002`)가 `screen-device-name`(기기 이름 시트 — 첫 등록(모델명 기본값) · 이름을 비웠을 때(저장 비활성) 두 프레임)을 안드로이드 기준으로 세웠다.

# 구조·수치 ↔ 구현 대응표

> 화면 목업(`screen-<슬러그>`)의 요소별 수치(여백·간격·크기·라운드·굵기·색)·요소 순서와 구현(`android/`) Compose 화면 코드의 레이아웃 수식을
> **요소 단위로** 짝지은 기계 판독용 표다. [`_impl-map.md`](./_impl-map.md) 가 「어느 파일과 어느 목업을 대조하는가」를 정하고,
> 토큰 정의는 [`_token-map.md`](./_token-map.md), 문구는 [`_copy-map.md`](./_copy-map.md) 가 맡는다. 이 표는 그 둘이 `기준 4` 로 넘긴 **화면별 적용** 대조다.
> 환산은 목업 CSS px = Compose dp(393dp 폭 프레임, 글자 크기는 sp, Tailwind 기본 스케일 `n` = 4n px), 색은 hex 일치다.
> 목업이 시각의 단일 진실 원천(SSOT)이므로 원칙은 **구현을 목업에 맞추는 것**이고, 의도됐거나 플랫폼상 불가피한 차이만
> [`_deviations.md`](./_deviations.md)(허용목록)에 사유를 적어 `허용 <ID>` 로 가리킨다.

## 대조 범위

화면 단위로 늘려 간다. 지금 표에 있는 화면은 **5개**다 — 나머지 `화면`·`부분` 행(`_impl-map.md`)은 아직 구조·수치 대조표가 없다(남은 기준 4 drift).
화면마다 표 E·M·S 한 벌을 두고, 아래 검산의 `SCREENS` 목록이 화면별 목업 파일·영역·요소 하위 트리의 루트(`roots`)·정방향 대상 파일을 정한다.

| 목업 | 구현 파일 | 범위 |
|---|---|---|
| `screen-affirmations-priority-edit` | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` (+ 그 화면이 쓰는 `designsystem/components/Sheet.kt`·`Card.kt`·`FilterPills.kt`·`AreaLabel.kt`) | 시트 본체 — 스크림·`Sheet`·`Handle`·제목·문장 카드·3-tier pill·도움말·액션(생성 · 생성 빈 문장 · 편집 세 프레임). 시트 아래 다짐 화면·탭 바·상태바는 범위 밖 |
| `screen-affirmations` | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` (+ 그 화면이 쓰는 `designsystem/components/ScreenHeader.kt`·`Card.kt`·`SwipeToDelete.kt`·`AreaLabel.kt`) | 다짐 탭 본체 — 헤더(영역 라벨·제목·추가 버튼)·스크롤 본문(히어로 카드·목록 헤더·정렬 칩·목록 행·스와이프 삭제 패널·범례)과 빈 상태·불러오는 중 두 프레임의 안내·진행 카드. 상태바·하단 탭 바와 시트(`PriorityEditSheet.kt` — 위 행)는 범위 밖 |
| `screen-scratchpad` | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` (+ 그 화면이 쓰는 `designsystem/components/ScreenHeader.kt`·`SwipeToDelete.kt`·`AreaLabel.kt`) | 임시공간 탭 본체 — 헤더(영역 라벨·미분류 배지·제목·부제·새 메모 버튼)·스크롤 본문(일자 머리·메모 카드·분류 이동 칩·스와이프 삭제 패널)과 빈 상태·불러오는 중·오류 세 프레임의 안내·진행 표시·오류 줄. 상태바·하단 탭 바, 「더 보기」 목록 프레임(`ui/RootScreen.kt` 의 `MoreList`), 추가 시트(`ScratchpadAddSheet.kt` — 목업 없음)와 우선순위 시트(`PriorityEditSheet.kt` — 첫 슬라이스)는 범위 밖 |
| `screen-todo-work` | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` (+ 그 화면이 쓰는 `todos/TodoRowParts.kt`·`todos/TodoAreaStyle.kt`·`todos/TodoRowMeta.kt` 와 `designsystem/components/ScreenHeader.kt`·`SwipeToDelete.kt`·`AreaLabel.kt`) | 회사 투두 탭 본체 — 영역 띠·헤더(영역 점·라벨·제목·요약 줄·추가 버튼)·검색 필드·스크롤 본문(섹션 머리·행·체크·메타 줄·스와이프 삭제 패널·분리 안내 상자)과 빈 상태·불러오는 중·오류 세 프레임의 안내·진행 표시·오류 줄. 개인 전용 자리(기한 필터 칩·우선순위 태그·달력 글리프)와 `screen-todo-personal`, 상태바·하단 탭 바, 편집 시트(`TodoEditSheet.kt` — 목업 없음)는 범위 밖 |
| `screen-device-name` | `android/app/src/main/java/com/dlddu/pocketaide/ui/DeviceNameSheet.kt` (+ 그 화면이 쓰는 `designsystem/components/Sheet.kt`·`Card.kt`·`PlainTextField.kt`) | 기기 이름 시트 본체 — 핸들·제목·설명·카드 안 한 줄 입력(첫 프레임은 기기 모델명 기본값 · 둘째 프레임은 비었을 때 placeholder)·1차 액션(저장)·2차 액션(건너뛰기). 시트 아래 탭 화면과 시트를 띄우는 쪽(`ui/RootScreen.kt`)은 범위 밖 |

## 판독 규약

- **요소**(표 E): 그 화면 목업의 요소 하위 트리 — 시트 화면은 스크림과 시트(`border-radius:24px 24px 0 0`) 하위 트리 — 에서, 측정 대상 토큰을 하나라도 가진 요소를 `class` 문자열(없으면 `style=…`)로 식별해 이름을 붙인다.
  여러 프레임에 같은 문자열로 나오는 요소는 한 요소다.
- **측정 대상 토큰**: 여백·간격·크기·자리(`p*`·`m*`·`gap`·`space-x`·`space-y`·`w`·`h`·`top`·`left` 의 숫자 스케일, `w-[Npx]`·`h-[Npx]`), `opacity-N`, `text-[Npx]`, `font-*` 굵기, `rounded*`, `border*`, `ring-*`, `divide-*`,
  `bg-*`·`text-*` 색(`/N` 불투명도 포함), `leading-*`, `tracking-*`, `serif`, `uppercase`, `animate-pulse`(값은 최소 불투명도 `0.5` 하나), `h-px`(1), 그리고 `style` 선언 전부. 화면이 `css` 옵션으로 지정한 클래스(`screen-scratchpad` 는 `.card`·`.stamp`, `screen-todo-work` 는 `.stamp`·`.check`·`.done`)는 목업 `<style>` 규칙의 선언 전부도 `style` 선언처럼 잰다. 같은 요소에서 나중 클래스의 규칙이 같은 속성을 다시 선언하면(`.check.done` 의 `background`) 앞 선언은 덮이고, 같은 요소에 `tracking-*` 유틸리티가 있으면 `.stamp` 의 `letter-spacing` 도 덮이므로 — 덮인 선언은 재지 않는다. 화면이 `svg` 옵션을 켜면 인라인 `<svg>` 의 `width`·`height` 도 `style` 선언처럼 잰다. 배치 클래스(`flex`·`grid`·`absolute`·`w-full`·`z-*` 등)와
  상호작용 클래스(`active:*`·`transition`)는 표 M 의 대상이 아니다 — 요소 순서·유무는 표 S 가 적는다.
- **역방향**(목업 → 구현): 표 E 의 요소마다 측정 대상 토큰이 표 M 에 한 행씩 나온다. `목업 값` 은 토큰을 px(색은 `#RRGGBB[/불투명도]`)로 환산한 값이다.
- **정방향**(구현 → 목업): 화면별 정방향 대상 — 위 「대조 범위」 표의 구현 파일(검산 `SCREENS` 의 `fwd`) 전체 — 의 수치 상수(`private val NAME = N.dp`·`N.sp`·`N.em`·`Nf`)와
  `DesignTokens.Spacing`/`Radius`/`Typography` 참조, `alpha = N` 는 모두 표 M 어느 행의 `구현 인용` 안에 나온다. 목업 토큰과 짝이 없는 수식은 `요소`·`목업 인용` 이 `—` 인 행이다.
  제외: 입력 필드 자리표시자 색(`placeholderColor` — 목업 텍스트 영역의 placeholder 는 브라우저 기본 스타일이라 측정 토큰이 없다).
  회사 화면이 쓰지 않는 개인 전용 자리(우선순위 태그·기한 필터 칩·달력 글리프의 크기 상수)도 정방향 대상에서 뺀다(`screen-todo-work` 의 `skip`, `TodoRowParts.kt` 는 `TodoPriorityTag` 앞까지).
- `구현 인용` 은 소스의 공백을 접은 조각이고, `구현 값` 의 숫자는 그 조각의 숫자(상수 이름·`DesignTokens.Spacing.xl` 같은 토큰 참조는 값으로 풀어서)에서, 색은 조각이 부르는
  `DesignTokens.Colors.<슬롯>(area)` 의 그 영역 라이트 팔레트(`GeneratedPalettes.kt`) 값에서 온다. 값이 공용 컴포넌트로 인자로 넘어가는 자리는 `구현 파일` 칸에 파일을 ` · ` 로 함께 적고, 인용마다 그중 한 파일에 있다.
  구현에 수식이 없는 자리의 `구현 값` 은 `시스템` 이고, 구현에 그 요소·수식 자체가 없으면 구현 열 셋이 `—` 다(`불일치`). 값은 단일 수식의 값만 읽는다 — 합으로만 맞는 값은 `불일치` 이고 근거 열이 실효 값을 적는다.
  `em` 자간은 그 요소의 글자 크기를 곱해 소수 첫째 자리까지 본다(구현이 `em` 계수로 적으면 계수끼리 비교한다).
- **판정** 열은 다음 중 하나다. 남은 구조·수치 drift 는 `불일치`·`목업 대기` 행이다.
  - `일치` — 목업 값과 구현 값이 같다(표 S: 같은 요소가 같은 순서·조건으로 있다).
  - `기본값 일치` — 정방향 전용. 목업은 클래스 없이 CSS 기본값(굵기 400·간격 0)으로 그리고 구현 값이 그 기본값과 같다.
  - `불일치` — 값이 다르거나 한쪽에 없다. 구현을 목업에 맞추거나(원칙), 의도·플랫폼 사유가 있으면 목업을 고치거나 허용목록에 등재해야 닫힌다.
  - `목업 대기` — 정방향 전용. 구현이 그리는 상태를 목업이 그리지 않는다.
  - `허용 <ID>` — 차이가 허용목록의 `### <ID>` 항목으로 문서화돼 있다.
- 대상 목업·구현 파일의 수치나 `_impl-map.md` 의 해당 행이 바뀌면 이 표를 함께 갱신한다. 아래 검산이 실패하면 표가 낡은 것이다.
  검산은 인용의 존재·환산·판정의 산술 정합을 확인한다(필요조건 — 인용이 그 요소의 자리인지는 근거 열이 적는다).

## 집계

남은 구조·수치 drift(`screen-affirmations-priority-edit`): 표 M `불일치` 1행 · `목업 대기` 0행, 표 S `불일치` 1행.
남은 구조·수치 drift(`screen-affirmations`): 표 M `불일치` 11행 · `목업 대기` 3행, 표 S `불일치` 1행.
남은 구조·수치 drift(`screen-scratchpad`): 표 M `불일치` 24행 · `목업 대기` 1행, 표 S `불일치` 2행.
남은 구조·수치 drift(`screen-todo-work`): 표 M `불일치` 23행 · `목업 대기` 0행, 표 S `불일치` 2행.
남은 구조·수치 drift(`screen-device-name`): 표 M `불일치` 1행 · `목업 대기` 0행, 표 S `불일치` 0행.

| 화면 | 표 | 판정 | 행 수 |
|---|---|---|---|
| `screen-affirmations-priority-edit` | M | 일치 | 101 |
| `screen-affirmations-priority-edit` | M | 기본값 일치 | 2 |
| `screen-affirmations-priority-edit` | M | 불일치 | 1 |
| `screen-affirmations-priority-edit` | M | 허용 | 3 |
| `screen-affirmations-priority-edit` | M | 목업 대기 | 0 |
| `screen-affirmations-priority-edit` | S | 일치 | 12 |
| `screen-affirmations-priority-edit` | S | 불일치 | 1 |
| `screen-affirmations-priority-edit` | S | 목업 대기 | 0 |
| `screen-affirmations` | M | 일치 | 139 |
| `screen-affirmations` | M | 기본값 일치 | 1 |
| `screen-affirmations` | M | 불일치 | 11 |
| `screen-affirmations` | M | 허용 | 4 |
| `screen-affirmations` | M | 목업 대기 | 3 |
| `screen-affirmations` | S | 일치 | 15 |
| `screen-affirmations` | S | 불일치 | 1 |
| `screen-affirmations` | S | 목업 대기 | 0 |
| `screen-scratchpad` | M | 일치 | 103 |
| `screen-scratchpad` | M | 기본값 일치 | 0 |
| `screen-scratchpad` | M | 불일치 | 24 |
| `screen-scratchpad` | M | 허용 | 5 |
| `screen-scratchpad` | M | 목업 대기 | 1 |
| `screen-scratchpad` | S | 일치 | 12 |
| `screen-scratchpad` | S | 불일치 | 2 |
| `screen-scratchpad` | S | 목업 대기 | 1 |
| `screen-todo-work` | M | 일치 | 124 |
| `screen-todo-work` | M | 기본값 일치 | 0 |
| `screen-todo-work` | M | 불일치 | 23 |
| `screen-todo-work` | M | 허용 | 18 |
| `screen-todo-work` | M | 목업 대기 | 0 |
| `screen-todo-work` | S | 일치 | 11 |
| `screen-todo-work` | S | 불일치 | 2 |
| `screen-todo-work` | S | 목업 대기 | 1 |
| `screen-todo-work` | S | 허용 | 1 |
| `screen-device-name` | M | 일치 | 47 |
| `screen-device-name` | M | 기본값 일치 | 0 |
| `screen-device-name` | M | 불일치 | 1 |
| `screen-device-name` | M | 허용 | 6 |
| `screen-device-name` | M | 목업 대기 | 0 |
| `screen-device-name` | S | 일치 | 11 |
| `screen-device-name` | S | 불일치 | 0 |
| `screen-device-name` | S | 목업 대기 | 0 |
| `screen-device-name` | S | 허용 | 0 |

## 표 E — 요소 (`screen-affirmations-priority-edit`) · 26행

| 요소 | 목업 선택 인용 |
|---|---|
| Backdrop | `absolute inset-0 bg-[#2E251A]/45 z-20` |
| Sheet | `absolute bottom-0 inset-x-0 bg-[var(--bg)] z-40` |
| Handle 여백 | `pt-2.5 pb-1.5 flex justify-center` |
| Handle 막대 | `style=width:36px;height:4px;border-radius:9999px;background:var(--rule)` |
| SheetHeader | `px-6 pt-2 pb-3` |
| 제목 | `text-[18px] font-bold tracking-tight` |
| SheetContent | `px-6 pb-3` |
| 입력 필드(생성) | `w-full bg-white rounded-[24px] border border-[var(--tan)] px-4 py-3.5 serif text-[16.5px] leading-[1.5] text-[var(--ink)] resize-none outline-none` |
| 문장 카드(편집) | `bg-white rounded-2xl border border-[var(--rule)] p-4 relative overflow-hidden` |
| 인용부호 글리프(편집) | `absolute -top-2 -left-1 text-[64px] leading-none text-[var(--tan)]/10 serif select-none` |
| 문장 필드(편집) | `serif text-[16.5px] leading-[1.5] text-[var(--ink)] relative block w-full bg-transparent resize-none outline-none` |
| 빈도 구역 | `mt-5` |
| 빈도 라벨 | `text-[11px] uppercase tracking-[0.22em] text-[var(--tan)] font-bold mb-2` |
| pill 줄 | `grid grid-cols-3 gap-2` |
| 비활성 pill | `py-3 rounded-full border border-[var(--rule)] text-[14px] text-stone-600 active:scale-95 transition flex flex-col items-center gap-1` |
| 활성 pill | `py-3 rounded-full bg-[var(--soft)] text-[14px] text-[var(--ink)] flex flex-col items-center gap-1 ring-1 ring-[var(--tan)]/40` |
| 점 줄 | `flex items-center gap-0.5` |
| 채운 점 | `w-1.5 h-1.5 rounded-full bg-[var(--tan)]` |
| 빈 점 | `w-1.5 h-1.5 rounded-full bg-[var(--tan)]/30` |
| 비활성 pill 라벨 | `font-medium` |
| 활성 pill 라벨 | `font-bold` |
| 도움말 | `mt-3 text-[11.5px] text-stone-500 leading-relaxed` |
| SheetActions | `px-6 pt-2 pb-7 border-t border-[var(--rule)]/60` |
| 저장 버튼 | `w-full py-3.5 rounded-full bg-[var(--ink)] text-[var(--bg)] text-[15px] font-bold active:scale-[0.98] transition` |
| 삭제 버튼(편집) | `w-full mt-1 py-3.5 rounded-full border-[1.4px] border-[#9C3F2D] text-[#9C3F2D] text-[15px] font-semibold active:scale-[0.98] transition` |
| 취소 버튼 | `w-full mt-1 py-2.5 text-[13px] text-stone-500 active:text-stone-700 transition` |

## 표 M — 수치 (`screen-affirmations-priority-edit`) · 107행

| 요소 | 목업 인용 | 목업 값 | 구현 파일 | 구현 인용 | 구현 값 | 판정 | 근거 |
|---|---|---|---|---|---|---|---|
| Backdrop | `bg-[#2E251A]/45` | #2E251A/0.45 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `scrimColor = DesignTokens.Colors.ink(area).copy(alpha = BACKDROP_OPACITY)` · `private const val BACKDROP_OPACITY = 0.45f` | #2E251A/0.45 | 일치 | `ModalBottomSheet` 스크림 — 영역 ink 45% |
| Sheet | `bg-[var(--bg)]` | #F4EBDD | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `containerColor = DesignTokens.Colors.surface(area)` | #F4EBDD | 일치 | 시트 배경 = 영역 surface |
| Sheet | `border-radius:24px 24px 0 0` | 24 24 0 0 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `shape = RoundedCornerShape(topStart = DesignTokens.Radius.cardLarge, topEnd = DesignTokens.Radius.cardLarge)` | 24 24 0 0 | 일치 | 위쪽 두 모서리만 24 — 아래 두 모서리는 인자를 주지 않아 0 |
| Sheet | `box-shadow:0 -8px 24px -4px rgba(28,38,36,.18)` | 0 -8 24 -4 rgba(28,38,36,.18) | — | — | — | 불일치 | 구현에 시트 그림자가 없다 — `ModalBottomSheet` 에 `shadowElevation` 을 주지 않아 기본 0 이고 `tonalElevation = 0.dp` 다. 목업은 위 가장자리에 y −8 · blur 24 · spread −4 · rgba(28,38,36,.18) 그림자를 그린다. 구현을 목업에 맞추거나(`shadowElevation`·`Modifier.shadow` — spread 는 Compose 에도 없어 근사) 허용목록에 사유를 남겨야 닫힌다. (2026-11-24 기준 — `_deviations.md` 에 이 자리를 덮는 항목이 없다. iOS `.shadow` 인자 한계를 사유로 한 `S2` 항목은 안드로이드 근거로 성립하지 않아 지웠다.) |
| — | — | 0 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `Column(Modifier.fillMaxWidth().verticalScroll(rememberScrollState()), content = content)` | 0 | 기본값 일치 | Handle(`dragHandle` 슬롯)과 시트 본문 사이 간격 — 목업은 인접 블록(여백 클래스 없음), 구현 본문 `Column` 은 간격 인자가 없다 |
| Handle 여백 | `pt-2.5` | 10 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `.padding(top = HANDLE_TOP, bottom = HANDLE_BOTTOM)` · `private val HANDLE_TOP = 10.dp` | 10 | 일치 | Handle 위 여백 |
| Handle 여백 | `pb-1.5` | 6 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `.padding(top = HANDLE_TOP, bottom = HANDLE_BOTTOM)` · `private val HANDLE_BOTTOM = 6.dp` | 6 | 일치 | Handle 아래 여백 |
| Handle 막대 | `width:36px` | 36 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `.size(width = HANDLE_WIDTH, height = HANDLE_HEIGHT)` · `private val HANDLE_WIDTH = 36.dp` | 36 | 일치 | 막대 너비 |
| Handle 막대 | `height:4px` | 4 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `.size(width = HANDLE_WIDTH, height = HANDLE_HEIGHT)` · `private val HANDLE_HEIGHT = 4.dp` | 4 | 일치 | 막대 높이 |
| Handle 막대 | `border-radius:9999px` | 9999 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `.clip(CircleShape) .background(DesignTokens.Colors.rule(area))` | 9999 | 일치 | 막대 라운드 — `CircleShape`(완전 둥근 모서리) |
| Handle 막대 | `background:var(--rule)` | #E5D7C0 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `.background(DesignTokens.Colors.rule(area))` | #E5D7C0 | 일치 | 막대 색 = 영역 rule |
| SheetHeader | `px-6` | 24 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `.padding(horizontal = SheetDefaults.horizontalPadding)` · `val horizontalPadding: Dp = DesignTokens.Spacing.xxl` | 24 | 일치 | 제목 좌우 여백 |
| SheetHeader | `pt-2` | 8 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `.padding(top = SheetDefaults.titleTopPadding)` · `val titleTopPadding: Dp = DesignTokens.Spacing.sm` | 8 | 일치 | 제목 위 여백 |
| SheetHeader | `pb-3` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `Column(verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.md)) { Text(` | 12 | 일치 | 제목 ↔ 본문 간격 = 시트 스택 간격 `Spacing.md` |
| 제목 | `text-[18px]` | 18 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `style = DesignTokens.Typography.style(SheetDefaults.titleSize, FontWeight.Bold)` · `val titleSize = 18.sp` | 18 | 일치 | 시트 제목 크기 |
| 제목 | `font-bold` | bold | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `style = DesignTokens.Typography.style(SheetDefaults.titleSize, FontWeight.Bold)` | bold | 일치 | 시트 제목 굵기 |
| 제목 | `tracking-tight` | -0.025em | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `.copy(letterSpacing = TITLE_TRACKING)` · `private val TITLE_TRACKING = (-0.5).sp` | -0.5 | 일치 | 제목 자간 — −0.025em × 18 = −0.45, 0.1sp 단위로 −0.5 |
| SheetContent | `px-6` | 24 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `Modifier.padding(horizontal = SheetDefaults.horizontalPadding), verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xl)` | 24 | 일치 | 본문 좌우 여백 |
| SheetContent | `pb-3` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `Column(verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.md)) { Text(` | 12 | 일치 | 본문 ↔ 액션 간격 = 시트 스택 간격 `Spacing.md`(+ 액션 `pt-2` 8 = 20) |
| 입력 필드(생성) | `bg-white` | #FFFFFF | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `.background(DesignTokens.Colors.card(area))` | #FFFFFF | 일치 | 필드 배경 = 영역 card |
| 입력 필드(생성) | `rounded-[24px]` | 24 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `val shape = RoundedCornerShape(CREATE_FIELD_RADIUS)` · `private val CREATE_FIELD_RADIUS = 24.dp` | 24 | 일치 | 생성 모드 필드 라운드 — 생성 모드 전용(편집 모드 문장 카드는 `Card(Medium)` 16) |
| 입력 필드(생성) | `border` | 1 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `.border(FIELD_BORDER, DesignTokens.Colors.accent(area), shape)` · `private val FIELD_BORDER = 1.dp` | 1 | 일치 | 보더 두께 |
| 입력 필드(생성) | `border-[var(--tan)]` | #8B6F47 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `.border(FIELD_BORDER, DesignTokens.Colors.accent(area), shape)` | #8B6F47 | 일치 | 생성 모드 필드 보더 색 = 영역 accent |
| 입력 필드(생성) | `px-4` | 16 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `.padding(horizontal = DesignTokens.Spacing.lg, vertical = CREATE_FIELD_VERTICAL)` | 16 | 일치 | 필드 좌우 안쪽 여백 = `Spacing.lg` |
| 입력 필드(생성) | `py-3.5` | 14 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `.padding(horizontal = DesignTokens.Spacing.lg, vertical = CREATE_FIELD_VERTICAL)` · `private val CREATE_FIELD_VERTICAL = 14.dp` | 14 | 일치 | 필드 상하 안쪽 여백 |
| 입력 필드(생성) | `serif` | serif | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `textStyle = DesignTokens.Typography.style(TEXT_SIZE, family = DesignTokens.Typography.Family.Serif)` | serif | 일치 | 다짐 문장 서체 |
| 입력 필드(생성) | `text-[16.5px]` | 16.5 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `textStyle = DesignTokens.Typography.style(TEXT_SIZE, family = DesignTokens.Typography.Family.Serif)` · `private val TEXT_SIZE = 16.5.sp` | 16.5 | 일치 | 다짐 문장 크기 |
| 입력 필드(생성) | `leading-[1.5]` | 1.5 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `.copy(lineHeight = TEXT_LINE_HEIGHT)` · `private val TEXT_LINE_HEIGHT = 1.5.em` · `minLines = TEXT_MIN_LINES, maxLines = TEXT_MAX_LINES` · `private const val TEXT_MIN_LINES = 2` · `private const val TEXT_MAX_LINES = 6` | 1.5 | 일치 | 다짐 문장 줄 높이 = 글자 크기의 1.5배 |
| 입력 필드(생성) | `text-[var(--ink)]` | #2E251A | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `textColor = ink` · `val ink = DesignTokens.Colors.ink(Area.Affirmations)` | #2E251A | 일치 | 다짐 문장 색 = 영역 ink |
| 문장 카드(편집) | `bg-white` | #FFFFFF | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Card.kt` | `.background(DesignTokens.Colors.card(area))` | #FFFFFF | 일치 | 카드 배경 = 영역 card |
| 문장 카드(편집) | `rounded-2xl` | 16 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Card.kt` | `val shape = RoundedCornerShape(padding.radius)` · `Medium(DesignTokens.Spacing.lg, DesignTokens.Radius.card)` | 16 | 일치 | 카드 라운드 — `CardPadding.Medium` 의 radius |
| 문장 카드(편집) | `border` | 1 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Card.kt` | `width = if (emphasized) EMPHASIZED_BORDER_WIDTH else BORDER_WIDTH` · `private val BORDER_WIDTH = 1.dp` | 1 | 일치 | 보더 두께(강조 아님) |
| 문장 카드(편집) | `border-[var(--rule)]` | #E5D7C0 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Card.kt` | `color = if (emphasized) DesignTokens.Colors.accent(area) else DesignTokens.Colors.rule(area)` | #E5D7C0 | 일치 | 보더 색 = 영역 rule(강조 아님) |
| 문장 카드(편집) | `p-4` | 16 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Card.kt` | `Card(area = area, padding = CardPadding.Medium, modifier = Modifier.fillMaxWidth())` · `Medium(DesignTokens.Spacing.lg, DesignTokens.Radius.card)` · `.padding(padding.value)` | 16 | 일치 | 카드 안쪽 여백 = `CardPadding.Medium` |
| 인용부호 글리프(편집) | `-top-2` | -8 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `.offset(x = QUOTE_OFFSET_X, y = QUOTE_OFFSET_Y)` · `private val QUOTE_OFFSET_Y = (-8).dp` · `Box(Modifier.fillMaxWidth().clip(RoundedCornerShape(DesignTokens.Radius.card)))` | -8 | 일치 | 글리프 세로 자리 — 카드 경계 기준 −8 의 겹침(`Box` 안 `offset`, 카드 라운드로 잘림 = 목업 `overflow-hidden`) |
| 인용부호 글리프(편집) | `-left-1` | -4 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `.offset(x = QUOTE_OFFSET_X, y = QUOTE_OFFSET_Y)` · `private val QUOTE_OFFSET_X = (-4).dp` | -4 | 일치 | 글리프 가로 자리 — 카드 경계 기준 −4 |
| 인용부호 글리프(편집) | `text-[64px]` | 64 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `style = DesignTokens.Typography.style(QUOTE_SIZE, family = DesignTokens.Typography.Family.Serif)` · `private val QUOTE_SIZE = 64.sp` | 64 | 일치 | 글리프 크기 |
| 인용부호 글리프(편집) | `leading-none` | 1 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `.copy(lineHeight = QUOTE_LINE_HEIGHT)` · `private val QUOTE_LINE_HEIGHT = 1.em` | 1 | 일치 | 글리프 줄 높이 = 글자 크기의 1배 |
| 인용부호 글리프(편집) | `text-[var(--tan)]/10` | #8B6F47/0.1 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `color = DesignTokens.Colors.accent(area).copy(alpha = QUOTE_OPACITY)` · `private const val QUOTE_OPACITY = 0.1f` | #8B6F47/0.1 | 일치 | 글리프 색 = 영역 accent 10% |
| 인용부호 글리프(편집) | `serif` | serif | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `style = DesignTokens.Typography.style(QUOTE_SIZE, family = DesignTokens.Typography.Family.Serif)` | serif | 일치 | 글리프 서체 |
| 문장 필드(편집) | `serif` | serif | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `textStyle = DesignTokens.Typography.style(TEXT_SIZE, family = DesignTokens.Typography.Family.Serif)` | serif | 일치 | 다짐 문장 서체 |
| 문장 필드(편집) | `text-[16.5px]` | 16.5 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `textStyle = DesignTokens.Typography.style(TEXT_SIZE, family = DesignTokens.Typography.Family.Serif)` · `private val TEXT_SIZE = 16.5.sp` | 16.5 | 일치 | 다짐 문장 크기 |
| 문장 필드(편집) | `leading-[1.5]` | 1.5 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `.copy(lineHeight = TEXT_LINE_HEIGHT)` · `private val TEXT_LINE_HEIGHT = 1.5.em` · `minLines = TEXT_MIN_LINES, maxLines = TEXT_MAX_LINES` · `private const val TEXT_MIN_LINES = 2` · `private const val TEXT_MAX_LINES = 6` | 1.5 | 일치 | 다짐 문장 줄 높이 = 글자 크기의 1.5배 |
| 문장 필드(편집) | `text-[var(--ink)]` | #2E251A | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `textColor = ink` · `val ink = DesignTokens.Colors.ink(Area.Affirmations)` | #2E251A | 일치 | 다짐 문장 색 = 영역 ink |
| 빈도 구역 | `mt-5` | 20 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xl)` | 20 | 일치 | 문장 카드 ↔ 노출 빈도 간격 = 본문 스택 간격 `Spacing.xl` |
| 빈도 라벨 | `text-[11px]` | 11 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/AreaLabel.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `DesignTokens.Typography.style(DesignTokens.Typography.captionXs, FontWeight.Bold)` · `val captionXs = 11.sp` | 11 | 일치 | `AreaLabel` 크기 |
| 빈도 라벨 | `uppercase` | uppercase | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/AreaLabel.kt` | `(text ?: AreaLabelDefaults.text(area)).uppercase()` | uppercase | 일치 | `AreaLabel` 대문자화 |
| 빈도 라벨 | `tracking-[0.22em]` | 0.22em | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/AreaLabel.kt` | `.copy(letterSpacing = tracking)` · `val tracking: TextUnit = 2.4.sp` | 2.4 | 일치 | 자간 0.22em × 11px = 2.42 → 2.4sp(`AreaLabel` 기본 자간) |
| 빈도 라벨 | `text-[var(--tan)]` | #8B6F47 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/AreaLabel.kt` | `color = accent` · `val accent = DesignTokens.Colors.accent(area)` | #8B6F47 | 일치 | 라벨 색 = 영역 accent |
| 빈도 라벨 | `font-bold` | bold | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/AreaLabel.kt` | `DesignTokens.Typography.style(DesignTokens.Typography.captionXs, FontWeight.Bold)` | bold | 일치 | 라벨 굵기 = `tokens.md` §3.4(영역 라벨은 항상 `font-bold`) |
| 빈도 라벨 | `mb-2` | 8 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `Column(verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm)) { AreaLabel(` | 8 | 일치 | 라벨 ↔ pill 간격 = `Spacing.sm` |
| pill 줄 | `gap-2` | 8 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/FilterPills.kt` | `horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm)` | 8 | 일치 | pill 사이 간격 |
| 비활성 pill | `py-3` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/FilterPills.kt` | `.padding(vertical = DesignTokens.Spacing.md)` | 12 | 일치 | pill 상하 여백 = `Spacing.md` |
| 비활성 pill | `rounded-full` | full | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/FilterPills.kt` | `.clip(CircleShape)` | full | 일치 | pill 모양 |
| 비활성 pill | `border` | 1 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/FilterPills.kt` | `.border(PILL_BORDER_WIDTH, if (active) accent.copy(alpha = 0.4f) else rule, CircleShape)` · `private val PILL_BORDER_WIDTH = 1.dp` | 1 | 일치 | 비활성 보더 두께 |
| 비활성 pill | `border-[var(--rule)]` | #E5D7C0 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/FilterPills.kt` | `.border(PILL_BORDER_WIDTH, if (active) accent.copy(alpha = 0.4f) else rule, CircleShape)` · `val rule = DesignTokens.Colors.rule(area)` | #E5D7C0 | 일치 | 비활성 보더 색 = 영역 rule |
| 비활성 pill | `text-[14px]` | 14 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `DesignTokens.Typography.body, if (active) FontWeight.Bold else FontWeight.Medium,` · `val body = 14.sp` | 14 | 일치 | pill 라벨 크기 |
| 비활성 pill | `text-stone-600` | #57534E | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/FilterPills.kt` | `CompositionLocalProvider(LocalContentColor provides if (active) ink else ink.copy(alpha = 0.55f))` · `val ink = DesignTokens.Colors.ink(area)` | #2E251A/0.55 | 허용 S1 | 비활성 라벨 색 — 목업 stone-600, 구현 영역 ink 55% |
| 비활성 pill | `gap-1` | 4 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `verticalArrangement = Arrangement.spacedBy(DOTS_LABEL_GAP)` · `private val DOTS_LABEL_GAP = 4.dp` | 4 | 일치 | 점 줄 ↔ 라벨 간격 |
| 활성 pill | `py-3` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/FilterPills.kt` | `.padding(vertical = DesignTokens.Spacing.md)` | 12 | 일치 | pill 상하 여백 = `Spacing.md` |
| 활성 pill | `rounded-full` | full | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/FilterPills.kt` | `.clip(CircleShape)` | full | 일치 | pill 모양 |
| 활성 pill | `bg-[var(--soft)]` | #EADCC2 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/FilterPills.kt` | `.background(if (active) soft else Color.Transparent)` · `val soft = DesignTokens.Colors.soft(area)` | #EADCC2 | 일치 | 활성 배경 = 영역 soft |
| 활성 pill | `text-[14px]` | 14 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `DesignTokens.Typography.body, if (active) FontWeight.Bold else FontWeight.Medium,` · `val body = 14.sp` | 14 | 일치 | pill 라벨 크기 |
| 활성 pill | `text-[var(--ink)]` | #2E251A | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/FilterPills.kt` | `CompositionLocalProvider(LocalContentColor provides if (active) ink else ink.copy(alpha = 0.55f))` · `val ink = DesignTokens.Colors.ink(area)` | #2E251A | 일치 | 활성 라벨 색 = 영역 ink |
| 활성 pill | `gap-1` | 4 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `verticalArrangement = Arrangement.spacedBy(DOTS_LABEL_GAP)` · `private val DOTS_LABEL_GAP = 4.dp` | 4 | 일치 | 점 줄 ↔ 라벨 간격 |
| 활성 pill | `ring-1` | 1 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/FilterPills.kt` | `.border(PILL_BORDER_WIDTH, if (active) accent.copy(alpha = 0.4f) else rule, CircleShape)` · `private val PILL_BORDER_WIDTH = 1.dp` | 1 | 일치 | 활성 외곽선 두께 — 활성도 같은 `border` 한 겹(비활성과 두께 같음) |
| 활성 pill | `ring-[var(--tan)]/40` | #8B6F47/0.4 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/FilterPills.kt` | `.border(PILL_BORDER_WIDTH, if (active) accent.copy(alpha = 0.4f) else rule, CircleShape)` · `val accent = DesignTokens.Colors.accent(area)` | #8B6F47/0.4 | 일치 | 활성 외곽선 색 = 영역 accent 40% |
| 점 줄 | `gap-0.5` | 2 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `Row(horizontalArrangement = Arrangement.spacedBy(DOT_GAP))` · `private val DOT_GAP = 2.dp` · `repeat(DOT_COUNT)` · `private const val DOT_COUNT = 3` | 2 | 일치 | 점 사이 간격 |
| 채운 점 | `w-1.5` | 6 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `.size(DOT_SIZE)` · `private val DOT_SIZE = 6.dp` | 6 | 일치 | 점 너비 |
| 채운 점 | `h-1.5` | 6 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `.size(DOT_SIZE)` · `private val DOT_SIZE = 6.dp` | 6 | 일치 | 점 높이 |
| 채운 점 | `rounded-full` | full | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `.background(accent.copy(alpha = if (index < filled) 1f else DOT_IDLE_OPACITY), CircleShape)` | full | 일치 | 점 모양 |
| 채운 점 | `bg-[var(--tan)]` | #8B6F47 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `.background(accent.copy(alpha = if (index < filled) 1f else DOT_IDLE_OPACITY), CircleShape)` · `val accent = DesignTokens.Colors.accent(Area.Affirmations)` | #8B6F47 | 일치 | 채운 점 색 = 영역 accent(불투명도 1) |
| 빈 점 | `w-1.5` | 6 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `.size(DOT_SIZE)` · `private val DOT_SIZE = 6.dp` | 6 | 일치 | 점 너비 |
| 빈 점 | `h-1.5` | 6 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `.size(DOT_SIZE)` · `private val DOT_SIZE = 6.dp` | 6 | 일치 | 점 높이 |
| 빈 점 | `rounded-full` | full | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `.background(accent.copy(alpha = if (index < filled) 1f else DOT_IDLE_OPACITY), CircleShape)` | full | 일치 | 점 모양 |
| 빈 점 | `bg-[var(--tan)]/30` | #8B6F47/0.3 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `.background(accent.copy(alpha = if (index < filled) 1f else DOT_IDLE_OPACITY), CircleShape)` · `val accent = DesignTokens.Colors.accent(Area.Affirmations)` · `private const val DOT_IDLE_OPACITY = 0.3f` | #8B6F47/0.3 | 일치 | 빈 점 색 = 영역 accent 30% |
| 비활성 pill 라벨 | `font-medium` | medium | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `DesignTokens.Typography.body, if (active) FontWeight.Bold else FontWeight.Medium,` | medium | 일치 | 비활성 라벨 굵기 |
| 활성 pill 라벨 | `font-bold` | bold | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `DesignTokens.Typography.body, if (active) FontWeight.Bold else FontWeight.Medium,` | bold | 일치 | 활성 라벨 굵기 |
| 도움말 | `mt-3` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `Column(verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.md)) { Column(verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm)) {` | 12 | 일치 | pill ↔ 도움말 간격 = 구역 스택 간격 `Spacing.md` |
| 도움말 | `text-[11.5px]` | 11.5 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `style = DesignTokens.Typography.style(HINT_SIZE)` · `private val HINT_SIZE = 11.5.sp` | 11.5 | 일치 | 도움말 크기 |
| 도움말 | `text-stone-500` | #78716C | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `color = DesignTokens.Colors.ink(area).copy(alpha = 0.55f)` · `val ink = DesignTokens.Colors.ink(Area.Affirmations)` | #2E251A/0.55 | 허용 S1 | 도움말 색 — 목업 stone-500, 구현 영역 ink 55% |
| 도움말 | `leading-relaxed` | 1.625 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `.copy(lineHeight = HINT_LINE_HEIGHT)` · `private val HINT_LINE_HEIGHT = 1.625.em` | 1.625 | 일치 | 도움말 줄 높이 = 글자 크기의 1.625배 |
| — | — | regular | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `style = DesignTokens.Typography.style(HINT_SIZE)` · `weight: FontWeight = FontWeight.Normal` | regular | 기본값 일치 | 도움말 굵기 — 목업은 굵기 클래스 없음(CSS 기본 400), 구현은 `style` 의 기본 `FontWeight.Normal` |
| SheetActions | `px-6` | 24 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `.padding(horizontal = SheetDefaults.horizontalPadding)` · `val horizontalPadding: Dp = DesignTokens.Spacing.xxl` | 24 | 일치 | 액션 좌우 여백 |
| SheetActions | `pt-2` | 8 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `.padding(top = DesignTokens.Spacing.sm, bottom = ACTIONS_BOTTOM)` | 8 | 일치 | 액션 위 여백 |
| SheetActions | `pb-7` | 28 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `.padding(top = DesignTokens.Spacing.sm, bottom = ACTIONS_BOTTOM)` · `private val ACTIONS_BOTTOM = 28.dp` | 28 | 일치 | 액션 아래 여백 |
| SheetActions | `border-t` | top 1 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `.fillMaxWidth() .height(RULE_HEIGHT)` · `private val RULE_HEIGHT = 1.dp` | top 1 | 일치 | 액션 위 구분선 — 좌우 여백 밖 전폭 1dp `Box`(표 S 9행) |
| SheetActions | `border-[var(--rule)]/60` | #E5D7C0/0.6 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `.background(DesignTokens.Colors.rule(area).copy(alpha = RULE_OPACITY))` · `private const val RULE_OPACITY = 0.6f` | #E5D7C0/0.6 | 일치 | 구분선 색 — rule 60% |
| 저장 버튼 | `py-3.5` | 14 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `.padding(vertical = ACTION_VERTICAL_PADDING)` · `private val ACTION_VERTICAL_PADDING = 14.dp` | 14 | 일치 | 저장 버튼 상하 여백 |
| 저장 버튼 | `rounded-full` | full | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `.clip(CircleShape) .background(DesignTokens.Colors.ink(area))` | full | 일치 | 저장 버튼 모양 |
| 저장 버튼 | `bg-[var(--ink)]` | #2E251A | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `.background(DesignTokens.Colors.ink(area))` | #2E251A | 일치 | 저장 버튼 배경 = 영역 ink |
| 저장 버튼 | `text-[var(--bg)]` | #F4EBDD | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `color = DesignTokens.Colors.surface(area)` | #F4EBDD | 일치 | 저장 버튼 글자 = 영역 surface |
| 저장 버튼 | `text-[15px]` | 15 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `style = DesignTokens.Typography.style(DesignTokens.Typography.bodyLg, FontWeight.Bold)` · `val bodyLg = 15.sp` | 15 | 일치 | 저장 버튼 글자 크기 |
| 저장 버튼 | `font-bold` | bold | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `style = DesignTokens.Typography.style(DesignTokens.Typography.bodyLg, FontWeight.Bold)` | bold | 일치 | 저장 버튼 글자 굵기 |
| 저장 버튼 | `opacity:.5` | 0.5 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `.alpha(if (enabled) 1f else DISABLED_OPACITY)` · `private const val DISABLED_OPACITY = 0.5f` | 0.5 | 일치 | 문장이 비면(`enabled = trimmed.isNotEmpty()`) 저장 버튼 50% — 「생성 — 문장이 비어 있을 때」 프레임의 저장 버튼 |
| 삭제 버튼(편집) | `mt-1` | 4 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `verticalArrangement = Arrangement.spacedBy(ACTIONS_GAP)` · `private val ACTIONS_GAP = DesignTokens.Spacing.xs` | 4 | 일치 | 저장 ↔ 삭제 간격 |
| 삭제 버튼(편집) | `py-3.5` | 14 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `.padding(vertical = ACTION_VERTICAL_PADDING)` · `private val ACTION_VERTICAL_PADDING = 14.dp` | 14 | 일치 | 삭제 버튼 상하 여백 |
| 삭제 버튼(편집) | `rounded-full` | full | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `.border(DESTRUCTIVE_STROKE, destructive, CircleShape)` | full | 일치 | 삭제 버튼 모양 |
| 삭제 버튼(편집) | `border-[1.4px]` | 1.4 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `.border(DESTRUCTIVE_STROKE, destructive, CircleShape)` · `private val DESTRUCTIVE_STROKE = 1.4.dp` | 1.4 | 일치 | 외곽선 두께 |
| 삭제 버튼(편집) | `border-[#9C3F2D]` | #9C3F2D | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `.border(DESTRUCTIVE_STROKE, destructive, CircleShape)` · `val destructive = DesignTokens.Colors.destructive(area)` | #9C3F2D | 일치 | 외곽선 색 = 다짐 destructive(`tokens.md` §1.10) |
| 삭제 버튼(편집) | `text-[#9C3F2D]` | #9C3F2D | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `color = destructive,` · `val destructive = DesignTokens.Colors.destructive(area)` | #9C3F2D | 일치 | 글자 색 = 다짐 destructive |
| 삭제 버튼(편집) | `text-[15px]` | 15 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `style = DesignTokens.Typography.style(DesignTokens.Typography.bodyLg, FontWeight.SemiBold)` · `val bodyLg = 15.sp` | 15 | 일치 | 삭제 버튼 글자 크기 |
| 삭제 버튼(편집) | `font-semibold` | semibold | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `style = DesignTokens.Typography.style(DesignTokens.Typography.bodyLg, FontWeight.SemiBold)` | semibold | 일치 | 삭제 버튼 글자 굵기 |
| 취소 버튼 | `mt-1` | 4 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `verticalArrangement = Arrangement.spacedBy(ACTIONS_GAP)` · `private val ACTIONS_GAP = DesignTokens.Spacing.xs` | 4 | 일치 | 앞 버튼 ↔ 취소 간격 |
| 취소 버튼 | `py-2.5` | 10 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `verticalPadding = CANCEL_VERTICAL` · `private val CANCEL_VERTICAL = 10.dp` · `.padding(vertical = verticalPadding)` | 10 | 일치 | 취소 상하 여백 — 시트가 `verticalPadding` 인자로 10 을 넘긴다(공용 기본값은 `Spacing.sm` 8) |
| 취소 버튼 | `text-[13px]` | 13 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `DesignTokens.Typography.style(DesignTokens.Typography.bodySm)` · `val bodySm = 13.sp` | 13 | 일치 | 취소 글자 크기 |
| 취소 버튼 | `text-stone-500` | #78716C | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `color = DesignTokens.Colors.ink(area).copy(alpha = 0.55f)` | #2E251A/0.55 | 허용 S1 | 취소 글자 색 — 목업 stone-500, 구현 영역 ink 55% |

## 표 S — 요소 순서·유무 (`screen-affirmations-priority-edit`) · 13행

행 순서가 목업 시트의 위 → 아래 순서다.

| # | 목업 요소 | 목업 인용 | 구현 파일 | 구현 인용 | 판정 | 근거 |
|---|---|---|---|---|---|---|
| 1 | Backdrop | `<div class="absolute inset-0 bg-[#2E251A]/45 z-20">` | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `scrimColor = DesignTokens.Colors.ink(area).copy(alpha = BACKDROP_OPACITY)` | 일치 | `ModalBottomSheet` 스크림이 시트 뒤 화면 전체(창)를 덮는다 |
| 2 | Handle | `<!-- Handle -->` | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `dragHandle = { Handle(area) }` | 일치 | 시트 맨 위(`dragHandle` 슬롯) |
| 3 | 제목 | `<!-- SheetHeader -->` | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `mode.title,` | 일치 | 생성 「새 다짐」 · 편집 「우선순위 설정」(문구는 `_copy-map.md`) |
| 4 | 문장 입력(생성 모드) | `<textarea rows="3" placeholder="다짐 문장을 입력하세요"` | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `} else { val shape = RoundedCornerShape(CREATE_FIELD_RADIUS)` · `minLines = TEXT_MIN_LINES, maxLines = TEXT_MAX_LINES` | 불일치 | 생성 모드는 장식 없는 입력 필드 하나(인용부호 글리프는 편집 분기에만 — 순서·유무는 같다). 다만 목업 `<textarea rows="3">` 은 세 줄 높이인데 구현은 `minLines = 2` 라 빈 필드가 두 줄 높이로 시작한다 — 구현을 `minLines = 3` 으로 맞추는 것이 원칙 |
| 5 | 문장 입력(편집 모드) | `<!-- 편집 중인 다짐 문장 (정서 본문 — serif 변형 허용). 편집 모드도 입력 필드` | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `AffirmationTextField(text = text, onTextChange = onTextChange) }` | 일치 | 편집 모드도 문장을 고칠 수 있는 입력 필드다 — 카드와 인용부호 글리프 안(PRD-5 AC1 「편집·삭제도 가능하다」). 목업 `rows="2"` = 구현 `minLines = 2` |
| 6 | 노출 빈도 라벨 | `노출 빈도</div>` | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `AreaLabel(area = area, text = "노출 빈도")` | 일치 | 문장 카드 아래 |
| 7 | 3-tier 단일 선택 | `<div class="grid grid-cols-3 gap-2">` | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `options = AffirmationPriority.entries,` | 일치 | 높음 · 보통 · 가끔 순(열거형 선언 순) 등폭 세 칸(`FilterPills` 의 `weight(1f)`), 칸마다 점 줄 위 · 라벨 아래 |
| 8 | 도움말 | `<p class="mt-3 text-[11.5px] text-stone-500 leading-relaxed">` | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `"위젯과 다짐 회전 노출에 얼마나 자주 등장할지 정합니다.` | 일치 | pill 줄 아래 |
| 9 | 액션 구분선 | `<div class="px-6 pt-2 pb-7 border-t border-[var(--rule)]/60">` | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `.height(RULE_HEIGHT)` | 일치 | 액션 영역 바로 위에 rule 60% 구분선 — 본문 스택 다음·액션 `Column` 앞 |
| 10 | 저장(1차 액션) | `저장` | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `label = "저장",` | 일치 | 전폭 채움 버튼 |
| 11 | 삭제(편집 모드 전용) | `<!-- 편집 모드 전용 destructive` | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `if (isEditing && onDelete != null) {` | 일치 | 저장과 취소 사이, 편집 모드에만 |
| 12 | 취소(2차 액션) | `취소` | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/PriorityEditSheet.kt` | `SheetCancelButton(` | 일치 | 글자만 있는 버튼, 맨 아래 |
| 13 | 시트 바닥 자리 | `<div class="absolute bottom-0 inset-x-0 bg-[var(--bg)] z-40"` | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `ModalBottomSheet(` | 일치 | 목업 시트는 탭 바(z-10) 위를 덮고 화면 바닥에 붙는다. 구현은 `ModalBottomSheet` 가 별도 창으로 탭 바 위에 떠 화면 바닥에 붙는다 |

## 표 E — 요소 (`screen-affirmations`) · 43행

| 요소 | 목업 선택 인용 |
|---|---|
| 헤더 행 | `absolute top-[54px] inset-x-0 px-5 pt-3 pb-2 z-20 flex items-end justify-between` |
| 영역 라벨 | `text-[11px] uppercase tracking-[0.22em] text-[var(--tan)] font-bold` |
| 제목 | `text-[24px] font-bold tracking-tight serif mt-0.5` |
| 추가 버튼 | `w-9 h-9 rounded-full border border-[var(--rule)] grid place-items-center bg-white/40` |
| 더하기 글리프 | `style=width:14px;height:14px` |
| 스크롤 본문 | `absolute top-[120px] bottom-[88px] inset-x-0 overflow-y-auto scroll px-5 pt-2 pb-6` |
| 히어로 카드 | `rounded-[28px] bg-white border border-[var(--rule)] p-6 relative overflow-hidden` |
| 인용부호 글리프 | `absolute -top-3 -left-3 text-[120px] leading-none text-[var(--tan)]/8 serif select-none` |
| 회전 라벨 줄 | `flex items-center gap-2 mb-3` |
| 회전 점 | `w-1.5 h-1.5 rounded-full bg-[var(--tan)] animate-pulse` |
| 회전 라벨 | `text-[10px] uppercase tracking-[0.22em] text-[var(--tan)] font-bold` |
| 히어로 문장 | `serif text-[22px] leading-[1.45] font-medium text-[var(--ink)]` |
| 히어로 하단 | `mt-5 pt-5 border-t border-[var(--rule)]` |
| 우선순위 메타 | `text-[11px] text-stone-500` |
| 메타 강조 | `font-bold text-[var(--ink)]` |
| 회전 버튼 줄 | `mt-3 flex justify-end` |
| 회전 버튼 | `flex items-center gap-1 text-[11px] font-semibold text-[var(--tan)]` |
| 회전 글리프 | `style=width:12px;height:12px` |
| 목록 헤더 | `flex items-baseline justify-between mt-5 mb-2` |
| 목록 제목 | `text-[14px] font-bold` |
| 정렬 칩 줄 | `flex items-center gap-1.5 text-[11px]` |
| 활성 칩 | `px-2 py-0.5 rounded-full bg-[var(--soft)] font-bold text-[var(--ink)]` |
| 비활성 칩 | `px-2 py-0.5 rounded-full text-stone-500` |
| 목록 | `space-y-2` |
| 목록 행 카드 | `bg-white rounded-2xl border border-[var(--rule)] p-3.5` |
| 행 내부 줄 | `flex items-start gap-3` |
| 점 세로열 | `flex flex-col gap-0.5 mt-1` |
| 채운 점 | `w-1.5 h-1.5 rounded-full bg-[var(--tan)]` |
| 행 문장 | `serif text-[15.5px] flex-1 leading-snug` |
| 빈 점 | `w-1.5 h-1.5 rounded-full bg-[var(--tan)]/30` |
| 출처 줄 | `mt-2 pt-2 border-t border-dashed border-[var(--rule)] text-[10.5px] text-stone-500` |
| 스와이프 행 틀 | `relative overflow-hidden rounded-2xl` |
| 삭제 패널 | `absolute inset-y-0 right-0 w-[74px] bg-[#9C3F2D] flex flex-col items-center justify-center gap-1 text-white` |
| 삭제 글리프 | `style=width:18px;height:18px` |
| 삭제 라벨 | `text-[12px] font-semibold` |
| 스와이프된 카드 | `relative -translate-x-[74px] bg-white rounded-2xl border border-[var(--rule)] p-3.5` |
| 범례 | `mt-5 px-3 py-2.5 rounded-xl bg-[var(--soft)]/60 text-[11px] text-stone-600 flex items-center gap-3` |
| 범례 항목 | `flex items-center gap-1.5` |
| 빈 상태 카드 | `rounded-[28px] bg-white border border-[var(--rule)] p-6` |
| 빈 상태 제목 | `serif text-[18px] font-bold text-[var(--ink)]` |
| 빈 상태 안내 | `mt-2 text-[11px] text-stone-500 leading-relaxed` |
| 로딩 카드 | `rounded-2xl bg-white border border-[var(--rule)] p-4` |
| 로딩 안쪽 | `py-5 flex justify-center` |

## 표 M — 수치 (`screen-affirmations`) · 158행

| 요소 | 목업 인용 | 목업 값 | 구현 파일 | 구현 인용 | 구현 값 | 판정 | 근거 |
|---|---|---|---|---|---|---|---|
| 헤더 행 | `px-5` | 20 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/ScreenHeader.kt` | `start = DesignTokens.Spacing.xl` · `end = DesignTokens.Spacing.xl` | 20 | 일치 | 헤더 좌우 여백 = `Spacing.xl` |
| 헤더 행 | `pt-3` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/ScreenHeader.kt` | `top = DesignTokens.Spacing.md` | 12 | 일치 | 헤더 위 여백 = `Spacing.md` |
| 헤더 행 | `pb-2` | 8 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/ScreenHeader.kt` | `bottomPadding: Dp = DesignTokens.Spacing.sm` · `bottom = bottomPadding` | 8 | 일치 | 헤더 아래 여백 — 이 화면은 `bottomPadding` 을 넘기지 않아 기본값 `Spacing.sm` |
| 영역 라벨 | `text-[11px]` | 11 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/AreaLabel.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `style = DesignTokens.Typography.style(DesignTokens.Typography.captionXs, FontWeight.Bold)` · `val captionXs = 11.sp` | 11 | 일치 | 영역 라벨 글자 크기 = `captionXs` |
| 영역 라벨 | `uppercase` | uppercase | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/AreaLabel.kt` | `(text ?: AreaLabelDefaults.text(area)).uppercase()` | uppercase | 일치 | 대문자 변환 |
| 영역 라벨 | `tracking-[0.22em]` | 0.22em | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/AreaLabel.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/ScreenHeader.kt` | `.copy(letterSpacing = tracking)` · `val tracking: TextUnit = 2.4.sp` · `labelTracking: TextUnit = AreaLabelDefaults.tracking` | 2.4 | 일치 | 자간 — 0.22em × 11 = 2.42, 0.1sp 단위로 2.4 |
| 영역 라벨 | `text-[var(--tan)]` | #8B6F47 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/AreaLabel.kt` | `val accent = DesignTokens.Colors.accent(area)` · `color = accent,` | #8B6F47 | 일치 | 라벨 색 = 영역 accent |
| 영역 라벨 | `font-bold` | bold | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/AreaLabel.kt` | `style = DesignTokens.Typography.style(DesignTokens.Typography.captionXs, FontWeight.Bold)` | bold | 일치 | 라벨 굵기 |
| 제목 | `text-[24px]` | 24 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/ScreenHeader.kt` | `titleSize: TextUnit = DEFAULT_TITLE_SIZE` · `private val DEFAULT_TITLE_SIZE = 24.sp` | 24 | 일치 | 제목 크기 — 이 화면은 `titleSize` 를 넘기지 않아 기본값 |
| 제목 | `font-bold` | bold | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/ScreenHeader.kt` | `DesignTokens.Typography.style(titleSize, FontWeight.Bold, titleFamily)` | bold | 일치 | 제목 굵기 |
| 제목 | `tracking-tight` | -0.025em | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/ScreenHeader.kt` | `.copy(letterSpacing = TITLE_TRACKING)` · `private val TITLE_TRACKING = (-0.025).em` | -0.025em | 일치 | 제목 자간 — `em` 계수끼리 비교 |
| 제목 | `serif` | serif | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/ScreenHeader.kt` | `titleFamily = DesignTokens.Typography.Family.Serif` · `DesignTokens.Typography.style(titleSize, FontWeight.Bold, titleFamily)` | serif | 일치 | 제목 서체 — 호출부가 `titleFamily = Serif` 로 넘긴다 |
| 제목 | `mt-0.5` | 2 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/ScreenHeader.kt` | `Column(verticalArrangement = Arrangement.spacedBy(labelSpacing))` · `labelSpacing: Dp = DEFAULT_LABEL_SPACING` · `private val DEFAULT_LABEL_SPACING = 2.dp` | 2 | 일치 | 영역 라벨 ↔ 제목 간격 |
| 추가 버튼 | `w-9` | 36 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `Modifier .size(ADD_BUTTON_SIZE)` · `private val ADD_BUTTON_SIZE = 36.dp` | 36 | 일치 | 버튼 너비 |
| 추가 버튼 | `h-9` | 36 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `Modifier .size(ADD_BUTTON_SIZE)` · `private val ADD_BUTTON_SIZE = 36.dp` | 36 | 일치 | 버튼 높이(정사각 `size`) |
| 추가 버튼 | `rounded-full` | full | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `.clip(CircleShape)` | full | 일치 | 원형 클립 |
| 추가 버튼 | `border` | 1 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `.border(BORDER_WIDTH, DesignTokens.Colors.rule(AREA), CircleShape)` · `private val BORDER_WIDTH = 1.dp` | 1 | 일치 | 보더 두께 |
| 추가 버튼 | `border-[var(--rule)]` | #E5D7C0 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `.border(BORDER_WIDTH, DesignTokens.Colors.rule(AREA), CircleShape)` | #E5D7C0 | 일치 | 보더 색 = 영역 rule |
| 추가 버튼 | `bg-white/40` | #FFFFFF/0.4 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `.background(DesignTokens.Colors.card(AREA).copy(alpha = ADD_FILL_OPACITY))` · `private const val ADD_FILL_OPACITY = 0.4f` | #FFFFFF/0.4 | 일치 | 배경 = 영역 card 40% |
| 더하기 글리프 | `width:14px` | 14 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `modifier = Modifier.size(ADD_ICON_SIZE)` · `private val ADD_ICON_SIZE = 14.dp` | 14 | 일치 | 글리프 너비 |
| 더하기 글리프 | `height:14px` | 14 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `modifier = Modifier.size(ADD_ICON_SIZE)` · `private val ADD_ICON_SIZE = 14.dp` | 14 | 일치 | 글리프 높이 |
| 스크롤 본문 | `px-5` | 20 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `start = DesignTokens.Spacing.xl, end = DesignTokens.Spacing.xl, top = DesignTokens.Spacing.sm, bottom = DesignTokens.Spacing.xl,` | 20 | 일치 | 본문 좌우 여백 = `Spacing.xl`(히어로·목록 행·범례가 같은 값) |
| 스크롤 본문 | `pt-2` | 8 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `start = DesignTokens.Spacing.xl, end = DesignTokens.Spacing.xl, top = DesignTokens.Spacing.sm, bottom = DesignTokens.Spacing.xl,` | 8 | 일치 | 본문 위 여백 = 히어로 상자 위 `Spacing.sm` |
| 스크롤 본문 | `pb-6` | 24 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `top = DesignTokens.Spacing.xl, bottom = DesignTokens.Spacing.xxl,` | 24 | 일치 | 목록 프레임의 본문 아래 여백 = 범례 아래 `Spacing.xxl` |
| 스크롤 본문 | `pb-6` | 24 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `start = DesignTokens.Spacing.xl, end = DesignTokens.Spacing.xl, top = DesignTokens.Spacing.sm, bottom = DesignTokens.Spacing.xl,` | 20 | 불일치 | 빈 상태·불러오는 중 프레임은 목록·범례가 없어 히어로 상자가 본문 끝이다 — 목업은 아래 24, 구현은 히어로 상자 아래 `Spacing.xl` 20(4 차이, 스크롤이 생길 때만 보인다). 구현을 24 로 맞추거나 목업을 고쳐야 닫힌다 |
| 히어로 카드 | `bg-white` | #FFFFFF | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Card.kt` | `.background(DesignTokens.Colors.card(area))` | #FFFFFF | 일치 | 카드 배경 = 영역 card |
| 히어로 카드 | `rounded-[28px]` | 28 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Card.kt` | `val shape = RoundedCornerShape(padding.radius)` · `Large(DesignTokens.Spacing.xxl, LARGE_RADIUS)` · `private val LARGE_RADIUS = 28.dp` | 28 | 일치 | 카드 라운드 — `CardPadding.Large` 의 radius |
| 히어로 카드 | `border` | 1 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Card.kt` | `width = if (emphasized) EMPHASIZED_BORDER_WIDTH else BORDER_WIDTH` · `private val BORDER_WIDTH = 1.dp` | 1 | 일치 | 보더 두께(강조 아님) |
| 히어로 카드 | `border-[var(--rule)]` | #E5D7C0 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Card.kt` | `color = if (emphasized) DesignTokens.Colors.accent(area) else DesignTokens.Colors.rule(area)` | #E5D7C0 | 일치 | 보더 색 = 영역 rule(강조 아님) |
| 히어로 카드 | `p-6` | 24 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Card.kt` | `Card(area = AREA, padding = CardPadding.Large, modifier = Modifier.fillMaxWidth())` · `Large(DesignTokens.Spacing.xxl, LARGE_RADIUS)` · `.padding(padding.value)` | 24 | 일치 | 카드 안쪽 여백 = `CardPadding.Large` |
| 인용부호 글리프 | `-top-3` | -12 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `modifier = Modifier.offset(x = HERO_QUOTE_OFFSET, y = HERO_QUOTE_OFFSET)` · `private val HERO_QUOTE_OFFSET = (-12).dp` | -12 | 일치 | 글리프 y 오프셋 — 카드 바깥 모서리 기준(`matchParentSize` 상자) |
| 인용부호 글리프 | `-left-3` | -12 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `modifier = Modifier.offset(x = HERO_QUOTE_OFFSET, y = HERO_QUOTE_OFFSET)` · `private val HERO_QUOTE_OFFSET = (-12).dp` | -12 | 일치 | 글리프 x 오프셋 |
| 인용부호 글리프 | `text-[120px]` | 120 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `DesignTokens.Typography.style(HERO_QUOTE_SIZE, family = DesignTokens.Typography.Family.Serif)` · `private val HERO_QUOTE_SIZE = 120.sp` | 120 | 일치 | 글리프 크기 |
| 인용부호 글리프 | `leading-none` | 1 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `.copy(lineHeight = HERO_QUOTE_LINE_HEIGHT)` · `private val HERO_QUOTE_LINE_HEIGHT = 1.em` | 1 | 일치 | 줄 높이 1배 |
| 인용부호 글리프 | `text-[var(--tan)]/8` | #8B6F47/0.08 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `color = accent.copy(alpha = HERO_QUOTE_OPACITY)` · `private const val HERO_QUOTE_OPACITY = 0.08f` · `val accent = DesignTokens.Colors.accent(AREA)` | #8B6F47/0.08 | 일치 | 글리프 색 = 영역 accent 8% |
| 인용부호 글리프 | `serif` | serif | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `DesignTokens.Typography.style(HERO_QUOTE_SIZE, family = DesignTokens.Typography.Family.Serif)` | serif | 일치 | 글리프 서체 |
| 회전 라벨 줄 | `gap-2` | 8 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm), verticalAlignment = Alignment.CenterVertically,` | 8 | 일치 | 점 ↔ 라벨 글자 간격 |
| 회전 라벨 줄 | `mb-3` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `Modifier.padding(bottom = DesignTokens.Spacing.md)` | 12 | 일치 | 라벨 줄 ↔ 문장 간격 |
| 회전 점 | `w-1.5` | 6 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `.size(DOT_SIZE) .alpha(opacity)` · `private val DOT_SIZE = 6.dp` | 6 | 일치 | 점 너비 |
| 회전 점 | `h-1.5` | 6 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `.size(DOT_SIZE) .alpha(opacity)` · `private val DOT_SIZE = 6.dp` | 6 | 일치 | 점 높이 |
| 회전 점 | `rounded-full` | full | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `.background(DesignTokens.Colors.accent(AREA), CircleShape)` | full | 일치 | 원형 |
| 회전 점 | `bg-[var(--tan)]` | #8B6F47 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `.background(DesignTokens.Colors.accent(AREA), CircleShape)` | #8B6F47 | 일치 | 점 색 = 영역 accent |
| 회전 점 | `animate-pulse` | 0.5 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `targetValue = PULSE_DIMMED_OPACITY` · `private const val PULSE_DIMMED_OPACITY = 0.5f` · `infiniteRepeatable(tween(PULSE_DURATION_MILLIS), RepeatMode.Reverse)` · `private const val PULSE_DURATION_MILLIS = 1000` | 0.5 | 일치 | 펄스의 최소 불투명도 0.5(값은 이 한 가지만 읽는다). 주기는 Tailwind `animate-pulse` 2s ↔ 구현 1000ms 왕복(`Reverse`) = 2s |
| 회전 라벨 | `text-[10px]` | 10 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `DesignTokens.Typography.style(DesignTokens.Typography.caption2xs, FontWeight.Bold)` · `val caption2xs = 10.sp` | 10 | 일치 | 회전 라벨 크기 = `caption2xs` |
| 회전 라벨 | `uppercase` | uppercase | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `"오늘 회전".uppercase()` | uppercase | 일치 | 대문자 변환 |
| 회전 라벨 | `tracking-[0.22em]` | 0.22em | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `.copy(letterSpacing = HERO_LABEL_TRACKING)` · `private val HERO_LABEL_TRACKING = 2.2.sp` | 2.2 | 일치 | 자간 — 0.22em × 10 = 2.2 |
| 회전 라벨 | `text-[var(--tan)]` | #8B6F47 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `val accent = DesignTokens.Colors.accent(AREA)` · `color = accent,` | #8B6F47 | 일치 | 라벨 색 = 영역 accent |
| 회전 라벨 | `font-bold` | bold | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `DesignTokens.Typography.style(DesignTokens.Typography.caption2xs, FontWeight.Bold)` | bold | 일치 | 라벨 굵기 |
| 히어로 문장 | `serif` | serif | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `HERO_TEXT_SIZE, FontWeight.Medium, DesignTokens.Typography.Family.Serif,` | serif | 일치 | 문장 서체 |
| 히어로 문장 | `text-[22px]` | 22 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `HERO_TEXT_SIZE, FontWeight.Medium, DesignTokens.Typography.Family.Serif,` · `private val HERO_TEXT_SIZE = 22.sp` | 22 | 일치 | 문장 크기 |
| 히어로 문장 | `leading-[1.45]` | 1.45 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `.copy(lineHeight = HERO_TEXT_LINE_HEIGHT)` · `private val HERO_TEXT_LINE_HEIGHT = 1.45.em` | 1.45 | 일치 | 줄 높이 1.45배 |
| 히어로 문장 | `font-medium` | medium | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `HERO_TEXT_SIZE, FontWeight.Medium, DesignTokens.Typography.Family.Serif,` | medium | 일치 | 문장 굵기 |
| 히어로 문장 | `text-[var(--ink)]` | #2E251A | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `val ink = DesignTokens.Colors.ink(AREA)` · `color = ink,` | #2E251A | 일치 | 문장 색 = 영역 ink |
| 히어로 하단 | `mt-5` | 20 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `Column(Modifier.padding(top = DesignTokens.Spacing.xl)) {` | 20 | 일치 | 문장 ↔ 구분선 간격 |
| 히어로 하단 | `pt-5` | 20 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `Modifier.padding(top = DesignTokens.Spacing.xl), verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.md),` | 20 | 일치 | 구분선 ↔ 메타 간격 |
| 히어로 하단 | `border-t` | top 1 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `Box(Modifier.fillMaxWidth().height(BORDER_WIDTH).background(DesignTokens.Colors.rule(AREA)))` | top 1 | 일치 | 위쪽 구분선 — 전폭 1dp `Box` |
| 히어로 하단 | `border-[var(--rule)]` | #E5D7C0 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `Box(Modifier.fillMaxWidth().height(BORDER_WIDTH).background(DesignTokens.Colors.rule(AREA)))` | #E5D7C0 | 일치 | 구분선 색 = 영역 rule |
| 우선순위 메타 | `text-[11px]` | 11 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `DesignTokens.Typography.style(DesignTokens.Typography.captionXs), color = ink.copy(alpha = 0.55f),` · `val captionXs = 11.sp` | 11 | 일치 | 메타 글자 크기 = `captionXs` |
| 우선순위 메타 | `text-stone-500` | #78716C | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `DesignTokens.Typography.style(DesignTokens.Typography.captionXs), color = ink.copy(alpha = 0.55f),` · `val ink = DesignTokens.Colors.ink(AREA)` | #2E251A/0.55 | 허용 S5 | 메타 글자 색 — 목업 stone-500, 구현 영역 ink 55% |
| 메타 강조 | `font-bold` | bold | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `SpanStyle(fontWeight = FontWeight.Bold, color = ink)` | bold | 일치 | 강조 굵기 |
| 메타 강조 | `text-[var(--ink)]` | #2E251A | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `SpanStyle(fontWeight = FontWeight.Bold, color = ink)` · `val ink = DesignTokens.Colors.ink(AREA)` | #2E251A | 일치 | 강조 색 = 영역 ink |
| 회전 버튼 줄 | `mt-3` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.md),` | 12 | 일치 | 메타 ↔ 회전 버튼 간격 = 구분선 아래 스택 간격 `Spacing.md` |
| 회전 버튼 | `gap-1` | 4 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs),` | 4 | 일치 | 글리프 ↔ 글자 간격 |
| 회전 버튼 | `text-[11px]` | 11 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `DesignTokens.Typography.captionXs, FontWeight.SemiBold,` | 11 | 일치 | 버튼 글자 크기 |
| 회전 버튼 | `font-semibold` | semibold | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `DesignTokens.Typography.captionXs, FontWeight.SemiBold,` | semibold | 일치 | 버튼 글자 굵기 |
| 회전 버튼 | `text-[var(--tan)]` | #8B6F47 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `val accent = DesignTokens.Colors.accent(AREA)` · `color = accent,` | #8B6F47 | 일치 | 버튼 글자 색 = 영역 accent |
| 회전 글리프 | `width:12px` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `modifier = Modifier.size(ROTATE_ICON_SIZE)` · `private val ROTATE_ICON_SIZE = 12.dp` | 12 | 일치 | 글리프 너비 |
| 회전 글리프 | `height:12px` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `modifier = Modifier.size(ROTATE_ICON_SIZE)` · `private val ROTATE_ICON_SIZE = 12.dp` | 12 | 일치 | 글리프 높이 |
| 목록 헤더 | `mt-5` | 20 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `top = DesignTokens.Spacing.sm, bottom = DesignTokens.Spacing.xl,` | 20 | 일치 | 히어로 ↔ 목록 헤더 간격 = 히어로 상자 아래 `Spacing.xl` |
| 목록 헤더 | `mb-2` | 8 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `.padding(start = DesignTokens.Spacing.xl, end = DesignTokens.Spacing.xl, bottom = DesignTokens.Spacing.sm)` · `vertical = DesignTokens.Spacing.sm / 2,` | 8+8/2 | 불일치 | 헤더 아래 8 에 첫 행의 위 여백 `Spacing.sm / 2` 4 가 더해져 헤더 ↔ 첫 행 실효 12 — 목업은 8. 행 여백을 행 사이로만 두거나 헤더 아래를 4 로 맞춰야 닫힌다 |
| 목록 제목 | `text-[14px]` | 14 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `DesignTokens.Typography.style(DesignTokens.Typography.body, FontWeight.Bold)` · `val body = 14.sp` | 14 | 일치 | 목록 제목 크기 = `body` |
| 목록 제목 | `font-bold` | bold | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `DesignTokens.Typography.style(DesignTokens.Typography.body, FontWeight.Bold)` | bold | 일치 | 목록 제목 굵기 |
| 정렬 칩 줄 | `gap-1.5` | 6 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `Row(horizontalArrangement = Arrangement.spacedBy(SORT_CHIP_GAP))` · `private val SORT_CHIP_GAP = 6.dp` | 6 | 일치 | 칩 사이 간격 |
| 정렬 칩 줄 | `text-[11px]` | 11 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `DesignTokens.Typography.captionXs, if (selected) FontWeight.Bold else FontWeight.Normal,` | 11 | 일치 | 칩 글자 크기 = `captionXs` |
| 활성 칩 | `px-2` | 8 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `.padding(horizontal = DesignTokens.Spacing.sm, vertical = SORT_CHIP_VERTICAL)` | 8 | 일치 | 칩 좌우 안쪽 여백 |
| 활성 칩 | `py-0.5` | 2 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `.padding(horizontal = DesignTokens.Spacing.sm, vertical = SORT_CHIP_VERTICAL)` · `private val SORT_CHIP_VERTICAL = 2.dp` | 2 | 일치 | 칩 상하 안쪽 여백 |
| 활성 칩 | `rounded-full` | full | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `.clip(CircleShape)` | full | 일치 | 칩 원형 |
| 활성 칩 | `bg-[var(--soft)]` | #EADCC2 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `.background(if (selected) DesignTokens.Colors.soft(AREA) else Color.Transparent)` | #EADCC2 | 일치 | 활성 칩 배경 = 영역 soft |
| 활성 칩 | `font-bold` | bold | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `if (selected) FontWeight.Bold else FontWeight.Normal,` | bold | 일치 | 활성 칩 굵기 |
| 활성 칩 | `text-[var(--ink)]` | #2E251A | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `color = if (selected) ink else ink.copy(alpha = 0.55f),` · `val ink = DesignTokens.Colors.ink(AREA)` | #2E251A | 일치 | 활성 칩 글자 색 = 영역 ink |
| 비활성 칩 | `px-2` | 8 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `.padding(horizontal = DesignTokens.Spacing.sm, vertical = SORT_CHIP_VERTICAL)` | 8 | 일치 | 칩 좌우 안쪽 여백 |
| 비활성 칩 | `py-0.5` | 2 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `.padding(horizontal = DesignTokens.Spacing.sm, vertical = SORT_CHIP_VERTICAL)` · `private val SORT_CHIP_VERTICAL = 2.dp` | 2 | 일치 | 칩 상하 안쪽 여백 |
| 비활성 칩 | `rounded-full` | full | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `.clip(CircleShape)` | full | 일치 | 칩 원형(배경은 투명) |
| 비활성 칩 | `text-stone-500` | #78716C | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `color = if (selected) ink else ink.copy(alpha = 0.55f),` · `val ink = DesignTokens.Colors.ink(AREA)` | #2E251A/0.55 | 허용 S5 | 비활성 칩 글자 색 — 목업 stone-500, 구현 영역 ink 55% |
| — | — | regular | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `if (selected) FontWeight.Bold else FontWeight.Normal,` | regular | 기본값 일치 | 비활성 칩 굵기 — 목업은 굵기 클래스 없음(CSS 기본 400), 구현은 `FontWeight.Normal` |
| 목록 | `space-y-2` | 8 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `vertical = DesignTokens.Spacing.sm / 2,` | 8/2+8/2 | 불일치 | 행 사이 간격이 간격 인자가 아니라 행마다 위·아래 `Spacing.sm / 2` 4 씩이라 인접 행 사이 실효 8(4+4) — 값은 목업과 같지만 단일 수식이 아닌 합이다 |
| 목록 행 카드 | `bg-white` | #FFFFFF | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Card.kt` | `.background(DesignTokens.Colors.card(area))` | #FFFFFF | 일치 | 카드 배경 = 영역 card |
| 목록 행 카드 | `rounded-2xl` | 16 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Card.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `val shape = RoundedCornerShape(padding.radius)` · `Small(SMALL_PADDING, DesignTokens.Radius.card)` · `val card = 16.dp` | 16 | 일치 | 카드 라운드 — `CardPadding.Small` 의 radius |
| 목록 행 카드 | `border` | 1 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Card.kt` | `width = if (emphasized) EMPHASIZED_BORDER_WIDTH else BORDER_WIDTH` · `private val BORDER_WIDTH = 1.dp` | 1 | 일치 | 보더 두께(강조 아님) |
| 목록 행 카드 | `border-[var(--rule)]` | #E5D7C0 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Card.kt` | `color = if (emphasized) DesignTokens.Colors.accent(area) else DesignTokens.Colors.rule(area)` | #E5D7C0 | 일치 | 보더 색 = 영역 rule(강조 아님) |
| 목록 행 카드 | `p-3.5` | 14 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Card.kt` | `Card(area = AREA, padding = CardPadding.Small, modifier = Modifier.fillMaxWidth())` · `Small(SMALL_PADDING, DesignTokens.Radius.card)` · `private val SMALL_PADDING = 14.dp` | 14 | 일치 | 카드 안쪽 여백 = `CardPadding.Small` |
| 행 내부 줄 | `gap-3` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `Row(horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.md), verticalAlignment = Alignment.Top)` | 12 | 일치 | 점 세로열 ↔ 문장 간격 |
| 점 세로열 | `gap-0.5` | 2 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `verticalArrangement = Arrangement.spacedBy(VERTICAL_DOT_GAP)` · `private val VERTICAL_DOT_GAP = 2.dp` · `repeat(DOT_COUNT) { index -> PriorityDot(filled = index < filled) }` · `private const val DOT_COUNT = 3` | 2 | 일치 | 점 사이 간격(점은 항상 3개 — `DOT_COUNT`) |
| 점 세로열 | `mt-1` | 4 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `Modifier.padding(top = VERTICAL_DOTS_TOP)` · `private val VERTICAL_DOTS_TOP = 4.dp` | 4 | 일치 | 점 세로열 위 여백 |
| 채운 점 | `w-1.5` | 6 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `.size(DOT_SIZE) .background(` · `private val DOT_SIZE = 6.dp` | 6 | 일치 | 점 너비 |
| 채운 점 | `h-1.5` | 6 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `.size(DOT_SIZE) .background(` · `private val DOT_SIZE = 6.dp` | 6 | 일치 | 점 높이 |
| 채운 점 | `rounded-full` | full | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `DesignTokens.Colors.accent(AREA).copy(alpha = if (filled) 1f else DOT_IDLE_OPACITY), CircleShape,` | full | 일치 | 점 원형 |
| 채운 점 | `bg-[var(--tan)]` | #8B6F47 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `DesignTokens.Colors.accent(AREA).copy(alpha = if (filled) 1f else DOT_IDLE_OPACITY), CircleShape,` | #8B6F47 | 일치 | 채운 점 색 = 영역 accent 100% |
| 행 문장 | `serif` | serif | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `DesignTokens.Typography.style(ROW_TEXT_SIZE, family = DesignTokens.Typography.Family.Serif)` | serif | 일치 | 행 문장 서체 |
| 행 문장 | `text-[15.5px]` | 15.5 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `DesignTokens.Typography.style(ROW_TEXT_SIZE, family = DesignTokens.Typography.Family.Serif)` · `private val ROW_TEXT_SIZE = 15.5.sp` | 15.5 | 일치 | 행 문장 크기 |
| 행 문장 | `leading-snug` | 1.375 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `.copy(lineHeight = ROW_TEXT_LINE_HEIGHT)` · `private val ROW_TEXT_LINE_HEIGHT = 1.375.em` | 1.375 | 일치 | 줄 높이 1.375배 |
| 빈 점 | `w-1.5` | 6 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `.size(DOT_SIZE) .background(` · `private val DOT_SIZE = 6.dp` | 6 | 일치 | 점 너비 |
| 빈 점 | `h-1.5` | 6 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `.size(DOT_SIZE) .background(` · `private val DOT_SIZE = 6.dp` | 6 | 일치 | 점 높이 |
| 빈 점 | `rounded-full` | full | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `DesignTokens.Colors.accent(AREA).copy(alpha = if (filled) 1f else DOT_IDLE_OPACITY), CircleShape,` | full | 일치 | 점 원형 |
| 빈 점 | `bg-[var(--tan)]/30` | #8B6F47/0.3 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `DesignTokens.Colors.accent(AREA).copy(alpha = if (filled) 1f else DOT_IDLE_OPACITY), CircleShape,` · `private const val DOT_IDLE_OPACITY = 0.3f` | #8B6F47/0.3 | 일치 | 빈 점 색 = 영역 accent 30% |
| 출처 줄 | `mt-2` | 8 | — | — | — | 불일치 | 구현 목록 행에 이 줄이 없다(`AffirmationRow` 는 점 세로열과 문장만 그린다 — `_copy-map.md` 의 「구현 대기」 행과 같은 자리). 줄을 구현하거나 목업에서 빼야 닫힌다 |
| 출처 줄 | `pt-2` | 8 | — | — | — | 불일치 | 구현 목록 행에 이 줄이 없다(`AffirmationRow` 는 점 세로열과 문장만 그린다 — `_copy-map.md` 의 「구현 대기」 행과 같은 자리) |
| 출처 줄 | `border-t` | top 1 | — | — | — | 불일치 | 구현 목록 행에 이 줄이 없다(`AffirmationRow` 는 점 세로열과 문장만 그린다 — `_copy-map.md` 의 「구현 대기」 행과 같은 자리) |
| 출처 줄 | `border-dashed` | dashed | — | — | — | 불일치 | 구현 목록 행에 이 줄이 없다(`AffirmationRow` 는 점 세로열과 문장만 그린다 — `_copy-map.md` 의 「구현 대기」 행과 같은 자리) |
| 출처 줄 | `border-[var(--rule)]` | #E5D7C0 | — | — | — | 불일치 | 구현 목록 행에 이 줄이 없다(`AffirmationRow` 는 점 세로열과 문장만 그린다 — `_copy-map.md` 의 「구현 대기」 행과 같은 자리) |
| 출처 줄 | `text-[10.5px]` | 10.5 | — | — | — | 불일치 | 구현 목록 행에 이 줄이 없다(`AffirmationRow` 는 점 세로열과 문장만 그린다 — `_copy-map.md` 의 「구현 대기」 행과 같은 자리) |
| 출처 줄 | `text-stone-500` | #78716C | — | — | — | 불일치 | 구현 목록 행에 이 줄이 없다(`AffirmationRow` 는 점 세로열과 문장만 그린다 — `_copy-map.md` 의 「구현 대기」 행과 같은 자리) |
| 스와이프 행 틀 | `rounded-2xl` | 16 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/SwipeToDelete.kt` · `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Card.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `modifier = modifier.clip(shape)` · `val shape = RoundedCornerShape(CardPadding.Small.radius)` · `Small(SMALL_PADDING, DesignTokens.Radius.card)` · `val card = 16.dp` | 16 | 일치 | 스와이프 행 틀 라운드 — 행 카드와 같은 `CardPadding.Small` radius 로 `clip` |
| 삭제 패널 | `w-[74px]` | 74 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/SwipeToDelete.kt` | `Modifier.width(ACTION_WIDTH).fillMaxHeight(),` · `private val ACTION_WIDTH = 74.dp` | 74 | 일치 | 삭제 패널 너비 |
| 삭제 패널 | `bg-[#9C3F2D]` | #9C3F2D | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/SwipeToDelete.kt` | `Modifier.fillMaxSize().background(DesignTokens.Colors.destructive(area)),` | #9C3F2D | 일치 | 패널 채움 = 영역 destructive(다짐 라이트 `#9C3F2D`) |
| 삭제 패널 | `gap-1` | 4 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/SwipeToDelete.kt` | `Arrangement.spacedBy(DesignTokens.Spacing.xs, Alignment.CenterVertically)` | 4 | 일치 | 글리프 ↔ 라벨 간격 |
| 삭제 패널 | `text-white` | #FFFFFF | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/SwipeToDelete.kt` | `tint = Color.White,` · `color = Color.White,` | #FFFFFF | 일치 | 글리프·라벨 색 = 흰색 |
| 삭제 글리프 | `width:18px` | 18 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/SwipeToDelete.kt` | `modifier = Modifier.size(TRASH_ICON_SIZE),` · `private val TRASH_ICON_SIZE = 18.dp` | 18 | 일치 | 휴지통 글리프 너비 |
| 삭제 글리프 | `height:18px` | 18 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/SwipeToDelete.kt` | `modifier = Modifier.size(TRASH_ICON_SIZE),` · `private val TRASH_ICON_SIZE = 18.dp` | 18 | 일치 | 휴지통 글리프 높이 |
| 삭제 라벨 | `text-[12px]` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/SwipeToDelete.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `DesignTokens.Typography.style(DesignTokens.Typography.captionSm, FontWeight.SemiBold)` · `val captionSm = 12.sp` | 12 | 일치 | 삭제 라벨 크기 = `captionSm` |
| 삭제 라벨 | `font-semibold` | semibold | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/SwipeToDelete.kt` | `DesignTokens.Typography.style(DesignTokens.Typography.captionSm, FontWeight.SemiBold)` | semibold | 일치 | 삭제 라벨 굵기 |
| 스와이프된 카드 | `bg-white` | #FFFFFF | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Card.kt` | `.background(DesignTokens.Colors.card(area))` | #FFFFFF | 일치 | 카드 배경 = 영역 card |
| 스와이프된 카드 | `rounded-2xl` | 16 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Card.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `val shape = RoundedCornerShape(padding.radius)` · `Small(SMALL_PADDING, DesignTokens.Radius.card)` · `val card = 16.dp` | 16 | 일치 | 카드 라운드 — `CardPadding.Small` 의 radius |
| 스와이프된 카드 | `border` | 1 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Card.kt` | `width = if (emphasized) EMPHASIZED_BORDER_WIDTH else BORDER_WIDTH` · `private val BORDER_WIDTH = 1.dp` | 1 | 일치 | 보더 두께(강조 아님) |
| 스와이프된 카드 | `border-[var(--rule)]` | #E5D7C0 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Card.kt` | `color = if (emphasized) DesignTokens.Colors.accent(area) else DesignTokens.Colors.rule(area)` | #E5D7C0 | 일치 | 보더 색 = 영역 rule(강조 아님) |
| 스와이프된 카드 | `p-3.5` | 14 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Card.kt` | `Card(area = AREA, padding = CardPadding.Small, modifier = Modifier.fillMaxWidth())` · `Small(SMALL_PADDING, DesignTokens.Radius.card)` · `private val SMALL_PADDING = 14.dp` | 14 | 일치 | 카드 안쪽 여백 = `CardPadding.Small` |
| 범례 | `mt-5` | 20 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `vertical = DesignTokens.Spacing.sm / 2,` · `top = DesignTokens.Spacing.xl, bottom = DesignTokens.Spacing.xxl,` | 8/2+20 | 불일치 | 마지막 행의 아래 여백 `Spacing.sm / 2` 4 에 범례 위 `Spacing.xl` 20 이 더해져 마지막 행 ↔ 범례 실효 24 — 목업은 20 |
| 범례 | `px-3` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `.padding(horizontal = DesignTokens.Spacing.md, vertical = LEGEND_VERTICAL)` | 12 | 일치 | 범례 좌우 안쪽 여백 |
| 범례 | `py-2.5` | 10 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `.padding(horizontal = DesignTokens.Spacing.md, vertical = LEGEND_VERTICAL)` · `private val LEGEND_VERTICAL = 10.dp` | 10 | 일치 | 범례 상하 안쪽 여백 |
| 범례 | `rounded-xl` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `val shape = RoundedCornerShape(LEGEND_RADIUS)` · `private val LEGEND_RADIUS = 12.dp` | 12 | 일치 | 범례 라운드 |
| 범례 | `bg-[var(--soft)]/60` | #EADCC2/0.6 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `.background(DesignTokens.Colors.soft(AREA).copy(alpha = LEGEND_FILL_OPACITY))` · `private const val LEGEND_FILL_OPACITY = 0.6f` | #EADCC2/0.6 | 일치 | 범례 배경 = 영역 soft 60% |
| 범례 | `text-[11px]` | 11 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `val style = DesignTokens.Typography.style(DesignTokens.Typography.captionXs)` · `val captionXs = 11.sp` | 11 | 일치 | 범례 글자 크기 = `captionXs` |
| 범례 | `text-stone-600` | #57534E | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `val color = DesignTokens.Colors.ink(AREA).copy(alpha = 0.7f)` | #2E251A/0.7 | 허용 S5 | 범례 글자 색 — 목업 stone-600, 구현 영역 ink 70% |
| 범례 | `gap-3` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `Arrangement.spacedBy(DesignTokens.Spacing.md), verticalAlignment = Alignment.CenterVertically,` | 12 | 일치 | 범례 항목 사이 간격 |
| 범례 항목 | `gap-1.5` | 6 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `horizontalArrangement = Arrangement.spacedBy(LEGEND_ITEM_GAP),` · `private val LEGEND_ITEM_GAP = 6.dp` | 6 | 일치 | 점 묶음 ↔ 라벨 간격 |
| 범례 항목 | `gap-1.5` | 6 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `Row(horizontalArrangement = Arrangement.spacedBy(HORIZONTAL_DOT_GAP))` · `private val HORIZONTAL_DOT_GAP = 6.dp` | 6 | 일치 | 범례 점 사이 간격(목업은 점도 같은 `flex gap-1.5` 의 자식) |
| 빈 상태 카드 | `bg-white` | #FFFFFF | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Card.kt` | `.background(DesignTokens.Colors.card(area))` | #FFFFFF | 일치 | 카드 배경 = 영역 card |
| 빈 상태 카드 | `rounded-[28px]` | 28 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Card.kt` | `val shape = RoundedCornerShape(padding.radius)` · `Large(DesignTokens.Spacing.xxl, LARGE_RADIUS)` · `private val LARGE_RADIUS = 28.dp` | 28 | 일치 | 카드 라운드 — `CardPadding.Large` 의 radius |
| 빈 상태 카드 | `border` | 1 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Card.kt` | `width = if (emphasized) EMPHASIZED_BORDER_WIDTH else BORDER_WIDTH` · `private val BORDER_WIDTH = 1.dp` | 1 | 일치 | 보더 두께(강조 아님) |
| 빈 상태 카드 | `border-[var(--rule)]` | #E5D7C0 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Card.kt` | `color = if (emphasized) DesignTokens.Colors.accent(area) else DesignTokens.Colors.rule(area)` | #E5D7C0 | 일치 | 보더 색 = 영역 rule(강조 아님) |
| 빈 상태 카드 | `p-6` | 24 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Card.kt` | `padding = CardPadding.Large,` · `Large(DesignTokens.Spacing.xxl, LARGE_RADIUS)` · `.padding(padding.value)` | 24 | 일치 | 카드 안쪽 여백 = `CardPadding.Large` |
| 빈 상태 제목 | `serif` | serif | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `DesignTokens.Typography.style(EMPTY_TITLE_SIZE, FontWeight.Bold, DesignTokens.Typography.Family.Serif)` | serif | 일치 | 빈 상태 제목 서체 |
| 빈 상태 제목 | `text-[18px]` | 18 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `DesignTokens.Typography.style(EMPTY_TITLE_SIZE, FontWeight.Bold, DesignTokens.Typography.Family.Serif)` · `private val EMPTY_TITLE_SIZE = 18.sp` | 18 | 일치 | 빈 상태 제목 크기 |
| 빈 상태 제목 | `font-bold` | bold | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `DesignTokens.Typography.style(EMPTY_TITLE_SIZE, FontWeight.Bold, DesignTokens.Typography.Family.Serif)` | bold | 일치 | 빈 상태 제목 굵기 |
| 빈 상태 제목 | `text-[var(--ink)]` | #2E251A | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `val ink = DesignTokens.Colors.ink(AREA)` · `color = ink,` | #2E251A | 일치 | 빈 상태 제목 색 = 영역 ink |
| 빈 상태 안내 | `mt-2` | 8 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `Column(verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm)) {` | 8 | 일치 | 제목 ↔ 안내 간격 |
| 빈 상태 안내 | `text-[11px]` | 11 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `DesignTokens.Typography.style(DesignTokens.Typography.captionXs) .copy(lineHeight = EMPTY_LINE_HEIGHT)` · `val captionXs = 11.sp` | 11 | 일치 | 빈 상태 안내 크기 = `captionXs` |
| 빈 상태 안내 | `text-stone-500` | #78716C | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `color = ink.copy(alpha = 0.55f),` · `val ink = DesignTokens.Colors.ink(AREA)` | #2E251A/0.55 | 허용 S5 | 빈 상태 안내 색 — 목업 stone-500, 구현 영역 ink 55% |
| 빈 상태 안내 | `leading-relaxed` | 1.625 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `.copy(lineHeight = EMPTY_LINE_HEIGHT)` · `private val EMPTY_LINE_HEIGHT = 1.625.em` | 1.625 | 일치 | 줄 높이 1.625배 |
| 로딩 카드 | `rounded-2xl` | 16 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Card.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `val shape = RoundedCornerShape(padding.radius)` · `Medium(DesignTokens.Spacing.lg, DesignTokens.Radius.card)` · `val card = 16.dp` | 16 | 일치 | 로딩 카드 라운드 — `CardPadding.Medium` 의 radius |
| 로딩 카드 | `bg-white` | #FFFFFF | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Card.kt` | `.background(DesignTokens.Colors.card(area))` | #FFFFFF | 일치 | 카드 배경 = 영역 card |
| 로딩 카드 | `border` | 1 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Card.kt` | `width = if (emphasized) EMPHASIZED_BORDER_WIDTH else BORDER_WIDTH` · `private val BORDER_WIDTH = 1.dp` | 1 | 일치 | 보더 두께(강조 아님) |
| 로딩 카드 | `border-[var(--rule)]` | #E5D7C0 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Card.kt` | `color = if (emphasized) DesignTokens.Colors.accent(area) else DesignTokens.Colors.rule(area)` | #E5D7C0 | 일치 | 보더 색 = 영역 rule(강조 아님) |
| 로딩 카드 | `p-4` | 16 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Card.kt` | `isLoading -> Card(area = AREA, modifier = Modifier.fillMaxWidth()) {` · `padding: CardPadding = CardPadding.Medium` · `Medium(DesignTokens.Spacing.lg, DesignTokens.Radius.card)` · `.padding(padding.value)` | 16 | 일치 | 카드 안쪽 여백 — 패딩을 넘기지 않아 기본값 `CardPadding.Medium` |
| 로딩 안쪽 | `py-5` | 20 | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `Modifier.fillMaxWidth().padding(vertical = DesignTokens.Spacing.xl),` | 20 | 일치 | 진행 표시 상하 여백 |
| — | — | — | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/ScreenHeader.kt` | `Column(verticalArrangement = Arrangement.spacedBy(TITLE_SUBTITLE_SPACING))` · `private val TITLE_SUBTITLE_SPACING = 2.dp` · `color = ink.copy(alpha = 0.55f),` · `DesignTokens.Typography.captionSm` | 2 | 목업 대기 | 헤더 부제 줄(제목 ↔ 부제 간격·부제 글자·55% 색) — 이 화면은 `subtitle` 을 넘기지 않아 그리지 않는다(다른 화면 목업이 그린다) |
| — | — | — | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/AreaLabel.kt` | `Box(Modifier.size(dotSize).background(accent, shape))` · `val dotSize: Dp = 6.dp` · `internal val dotGap: Dp = 6.dp` | 6 | 목업 대기 | 영역 라벨의 점 옵션 — 이 화면은 `showsDot` 를 켜지 않고 목업 라벨도 점이 없다 |
| — | — | — | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Card.kt` | `private val EMPHASIZED_BORDER_WIDTH = 2.dp` | 2 | 목업 대기 | 강조 카드 보더 2dp — 이 화면의 카드는 모두 강조하지 않는다 |

## 표 S — 요소 순서·유무 (`screen-affirmations`) · 16행

행 순서가 목업 화면의 위 → 아래 순서다(목록 프레임 → 빈 상태 → 불러오는 중).

| # | 목업 요소 | 목업 인용 | 구현 파일 | 구현 인용 | 판정 | 근거 |
|---|---|---|---|---|---|---|
| 1 | 헤더(영역 라벨 → 제목, 우측 끝 추가 버튼) | `<!-- header -->` | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `ScreenHeader( area = AREA,` | 일치 | `ScreenHeader` 가 왼쪽에 영역 라벨 위 · 제목 아래, `trailing` 이 오른쪽 끝(`Spacer(weight 1f)` 뒤) |
| 2 | 추가 버튼 | `<path d="M12 5v14M5 12h14"/>` | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `trailing = { AddButton(onClick = { sheetMode = PriorityEditMode.Create }) },` | 일치 | 헤더 오른쪽의 더하기 원형 버튼 — 누르면 생성 모드 시트 |
| 3 | 히어로 카드 | `<!-- HERO: rotating affirmation -->` | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `HeroSection( hero = state.heroItem,` | 일치 | 스크롤 본문 맨 위, 헤더 바로 아래 |
| 4 | 회전 라벨 줄 | `animate-pulse"></span>` | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `"오늘 회전".uppercase(),` | 일치 | 펄스 점 → 라벨 글자 순(문구 차이는 `_copy-map.md`) |
| 5 | 히어로 문장 | `<p class="serif text-[22px] leading-[1.45] font-medium text-[var(--ink)]">` | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `hero.text,` | 일치 | 라벨 줄 아래 |
| 6 | 구분선 · 우선순위 메타 | `<span class="text-[11px] text-stone-500">우선순위 ` | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `append("우선순위 ")` | 일치 | 문장 아래 구분선 다음에 「우선순위 …」(강조 굵게). 목업의 「· 13회 노출」 꼬리는 구현에 없다(`_copy-map.md`) |
| 7 | 수동 회전 버튼 | `<!-- 수동 회전` | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `"다른 다짐 보기",` | 일치 | 메타 아래 오른쪽 끝 정렬 버튼(글리프 → 글자) |
| 8 | 목록 헤더 | `<!-- list header -->` | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `ListHeader( count = state.items.size,` | 일치 | 히어로 아래 — 「전체 N개」 왼쪽 · 정렬 칩 오른쪽. 다짐이 하나 이상일 때만 |
| 9 | 정렬 칩 | `우선순위 순</button>` | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `AffirmationSortOrder.entries.forEach { order ->` | 일치 | 우선순위 순 → 최신순(열거형 선언 순) |
| 10 | 목록 행 | `<!-- priority dots: high -->` | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `Row(horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.md), verticalAlignment = Alignment.Top) { PriorityDotsVertical(item.priority)` | 일치 | 점 세로열 왼쪽 · 문장 오른쪽(`weight(1f)`) |
| 11 | 출처 줄(임시공간에서 이동) | `임시공간에서 이동 · 어제 22:51</div>` | — | — | 불일치 | 목업은 임시공간에서 옮겨 온 다짐 행 아래 점선 구분선과 출처 줄을 그리지만 구현 `AffirmationRow` 에는 이 줄이 없다 |
| 12 | 스와이프된 행 | `<!-- 스와이프된 행` | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `SwipeToDelete( area = AREA,` | 일치 | 행을 왼쪽으로 밀면 오른쪽에 destructive 패널(휴지통 → 「삭제」)이 드러난다(`dismissDirection == EndToStart` 일 때만 그린다) |
| 13 | 범례 | `<!-- legend -->` | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `PriorityLegend( Modifier.padding(` | 일치 | 목록 아래 — 자주 노출 · 보통 · 가끔 순. 목록이 있을 때만 |
| 14 | 빈 상태 카드 | `<!-- 빈 상태: 히어로 자리의 안내 카드` | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `else -> EmptyHero()` | 일치 | 히어로 자리에 안내 카드 — 목록 헤더·목록·범례는 `if (state.items.isNotEmpty())` 안이라 그리지 않는다 |
| 15 | 불러오는 중 카드 | `<!-- 불러오는 중: 히어로 자리의 진행 표시 카드` | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `isLoading -> Card(area = AREA, modifier = Modifier.fillMaxWidth()) {` | 일치 | 히어로 자리에 진행 표시 카드. 처음 불러올 때는 목록이 비어 있어 목록·범례도 없다 |
| 16 | 진행 표시 | `<span class="spinner animate-spin"></span>` | `android/app/src/main/java/com/dlddu/pocketaide/affirmations/AffirmationsScreen.kt` | `CircularProgressIndicator(color = DesignTokens.Colors.accent(AREA))` | 일치 | 카드 안 가운데 진행 표시 하나 — 크기·두께는 시스템(`CircularProgressIndicator`)이 정하며 목업 주석도 「시스템이 정한다」고 적는다(`.spinner` 의 20×20 은 측정 대상이 아니다) |

## 표 E — 요소 (`screen-scratchpad`) · 37행

| 요소 | 목업 선택 인용 |
|---|---|
| 헤더 행 | `absolute top-[54px] inset-x-0 px-5 pt-3 pb-3 z-20` |
| 라벨 줄 | `flex items-center gap-2` |
| 영역 라벨 | `text-[11px] uppercase tracking-[0.2em] text-[var(--warm)] font-bold` |
| 미분류 배지 | `bg-[var(--warm)] text-white text-[10px] font-bold px-1.5 py-0.5 rounded-md stamp` |
| 제목 | `text-[26px] font-bold tracking-tight mt-0.5` |
| 부제 | `text-[12px] text-stone-500 mt-0.5` |
| 새 메모 버튼 | `px-3 py-1.5 rounded-full bg-[var(--ink)] text-[var(--paper)] text-[12px] font-semibold flex items-center gap-1` |
| 더하기 글리프 | `style=width:13px;height:13px` |
| 스크롤 본문 | `absolute top-[180px] bottom-[88px] inset-x-0 overflow-y-auto scroll px-5 pt-1 pb-6 space-y-2.5` |
| 첫 일자 머리 | `flex items-center gap-2 pt-1` |
| 일자 라벨 | `text-[10.5px] tracking-[0.2em] text-stone-500 font-semibold uppercase` |
| 일자 구분선 | `flex-1 h-px bg-[var(--rule)]` |
| 일자 개수 | `text-[10.5px] text-stone-400 stamp` |
| 음성 카드 | `card rounded-2xl p-4 relative` |
| 카드 메타 줄 | `flex items-start justify-between gap-3 mb-1.5` |
| 출처 묶음 | `flex items-center gap-1.5` |
| 숏컷 출처 점 | `w-1.5 h-1.5 rounded-full bg-[var(--warm)]` |
| 숏컷 출처 라벨 | `text-[10.5px] uppercase tracking-wider font-semibold text-[var(--warm)]` |
| 카드 시각 | `text-[11px] text-stone-400 stamp` |
| 카드 본문 | `text-[15px] leading-relaxed` |
| 음성 부가 줄 | `mt-2.5 pt-2.5 border-t border-[var(--rule)] flex items-center justify-between` |
| 음성 인식 메모 | `text-[11px] text-stone-500 italic` |
| 분류 링크 | `text-[11px] font-semibold text-[var(--ink)]/70 underline underline-offset-2` |
| 메모 카드 | `card rounded-2xl p-4` |
| 탭 입력 출처 점 | `w-1.5 h-1.5 rounded-full bg-stone-500` |
| 탭 입력 출처 라벨 | `text-[10.5px] uppercase tracking-wider font-semibold text-stone-600` |
| 분류 칩 줄 | `mt-3 flex gap-1.5 flex-wrap` |
| 분류 칩 | `px-2.5 py-1 rounded-full bg-white/60 border border-[var(--rule)] text-[11px] font-medium` |
| 이후 일자 머리 | `flex items-center gap-2 pt-3` |
| 스와이프 행 틀 | `relative overflow-hidden rounded-2xl` |
| 삭제 패널 | `absolute inset-y-0 right-0 w-[74px] bg-[#9C3F2D] flex flex-col items-center justify-center gap-1 text-white` |
| 삭제 글리프 | `style=width:18px;height:18px` |
| 삭제 라벨 | `text-[12px] font-semibold` |
| 스와이프된 카드 | `relative -translate-x-[74px] card rounded-2xl p-4` |
| 빈 상태 안내 | `py-5 text-[14px] text-stone-500 leading-relaxed` |
| 로딩 안쪽 | `py-5 flex justify-center` |
| 오류 줄 | `text-[11px] text-[#9C3F2D]` |

## 표 M — 수치 (`screen-scratchpad`) · 133행

| 요소 | 목업 인용 | 목업 값 | 구현 파일 | 구현 인용 | 구현 값 | 판정 | 근거 |
|---|---|---|---|---|---|---|---|
| 헤더 행 | `px-5` | 20 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/ScreenHeader.kt` | `start = DesignTokens.Spacing.xl` · `end = DesignTokens.Spacing.xl` | 20 | 일치 | 헤더 좌우 여백 = `Spacing.xl` |
| 헤더 행 | `pt-3` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/ScreenHeader.kt` | `top = DesignTokens.Spacing.md` | 12 | 일치 | 헤더 위 여백 = `Spacing.md` |
| 헤더 행 | `pb-3` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/ScreenHeader.kt` | `bottomPadding = DesignTokens.Spacing.md,` · `bottomPadding: Dp = DesignTokens.Spacing.sm` · `bottom = bottomPadding` | 12 | 일치 | 헤더 아래 여백 — 이 화면은 `bottomPadding` 에 `Spacing.md` 를 넘긴다(기본값 `Spacing.sm` 8 을 덮는다) |
| 라벨 줄 | `gap-2` | 8 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.padding(start = DesignTokens.Spacing.sm)` | 8 | 일치 | 영역 라벨 ↔ 미분류 배지 간격 — 배지 왼쪽 여백 `Spacing.sm`(`ScreenHeader` 의 라벨 `Row` 자체는 간격 인자가 없다) |
| 영역 라벨 | `text-[11px]` | 11 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/AreaLabel.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `style = DesignTokens.Typography.style(DesignTokens.Typography.captionXs, FontWeight.Bold)` · `val captionXs = 11.sp` | 11 | 일치 | 영역 라벨 글자 크기 = `captionXs` |
| 영역 라벨 | `uppercase` | uppercase | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/AreaLabel.kt` | `(text ?: AreaLabelDefaults.text(area)).uppercase()` | uppercase | 일치 | 대문자 변환 |
| 영역 라벨 | `tracking-[0.2em]` | 0.2em | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/AreaLabel.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/ScreenHeader.kt` | `.copy(letterSpacing = tracking)` · `val tracking: TextUnit = 2.4.sp` · `labelTracking = LABEL_TRACKING,` · `private val LABEL_TRACKING = 2.2.sp` | 2.2 | 일치 | 자간 — 0.2em × 11 = 2.2. 이 화면은 `labelTracking` 에 2.2sp 를 넘긴다(`AreaLabel` 기본 2.4 를 덮는다) |
| 영역 라벨 | `text-[var(--warm)]` | #B6855E | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/AreaLabel.kt` | `val accent = DesignTokens.Colors.accent(area)` · `color = accent,` | #B6855E | 일치 | 라벨 색 = 영역 accent |
| 영역 라벨 | `font-bold` | bold | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/AreaLabel.kt` | `DesignTokens.Typography.style(DesignTokens.Typography.captionXs, FontWeight.Bold)` | bold | 일치 | 라벨 굵기 |
| 미분류 배지 | `bg-[var(--warm)]` | #B6855E | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.background(DesignTokens.Colors.accent(AREA))` | #B6855E | 일치 | 배지 배경 = 영역 accent |
| 미분류 배지 | `text-white` | #FFFFFF | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `color = Color.White,` | #FFFFFF | 일치 | 배지 글자 색 = 흰색 |
| 미분류 배지 | `text-[10px]` | 10 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `DesignTokens.Typography.style(DesignTokens.Typography.caption2xs, FontWeight.Bold)` · `val caption2xs = 10.sp` | 10 | 일치 | 배지 글자 크기 = `caption2xs` |
| 미분류 배지 | `font-bold` | bold | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `DesignTokens.Typography.style(DesignTokens.Typography.caption2xs, FontWeight.Bold)` | bold | 일치 | 배지 글자 굵기 |
| 미분류 배지 | `px-1.5` | 6 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.padding(horizontal = BADGE_HORIZONTAL, vertical = BADGE_VERTICAL)` · `private val BADGE_HORIZONTAL = 6.dp` | 6 | 일치 | 배지 좌우 안쪽 여백 |
| 미분류 배지 | `py-0.5` | 2 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.padding(horizontal = BADGE_HORIZONTAL, vertical = BADGE_VERTICAL)` · `private val BADGE_VERTICAL = 2.dp` | 2 | 일치 | 배지 상하 안쪽 여백 |
| 미분류 배지 | `rounded-md` | 6 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.clip(RoundedCornerShape(BADGE_RADIUS))` · `private val BADGE_RADIUS = 6.dp` | 6 | 일치 | 배지 라운드 |
| 미분류 배지 | `font-family:'SF Mono','Menlo',monospace` | monospace | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `style = DesignTokens.Typography.style(DesignTokens.Typography.caption2xs, FontWeight.Bold)` · `family: Family = Family.Sans,` | sans | 불일치 | 목업 `.stamp` 클래스는 고정폭 서체(`SF Mono`·`Menlo`)로 숫자를 그리는데 구현 배지는 산세리프(`Family.Sans`)에 `fontFeatureSettings = "tnum"`(숫자 폭 맞춤)만 줘 고정폭 서체가 아니다 — 구현을 `FontFamily.Monospace` 로 맞추거나 목업을 고쳐야 닫힌다 |
| 미분류 배지 | `letter-spacing:.05em` | 0.05em | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `letterSpacing = (-0.01).em` | -0.01em | 불일치 | 목업 `.stamp` 는 자간 +0.05em 인데 구현 배지는 `Typography.style` 기본 자간 −0.01em 을 그대로 쓴다(`letterSpacing` 을 덮지 않는다) |
| 제목 | `text-[26px]` | 26 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/ScreenHeader.kt` | `titleSize = TITLE_SIZE,` · `private val TITLE_SIZE = 26.sp` · `titleSize: TextUnit = DEFAULT_TITLE_SIZE` · `private val DEFAULT_TITLE_SIZE = 24.sp` | 26 | 일치 | 제목 크기 — 이 화면은 `titleSize` 에 26sp 를 넘긴다(`ScreenHeader` 기본 24 를 덮는다) |
| 제목 | `font-bold` | bold | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/ScreenHeader.kt` | `DesignTokens.Typography.style(titleSize, FontWeight.Bold, titleFamily)` | bold | 일치 | 제목 굵기 |
| 제목 | `tracking-tight` | -0.025em | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/ScreenHeader.kt` | `.copy(letterSpacing = TITLE_TRACKING)` · `private val TITLE_TRACKING = (-0.025).em` | -0.025em | 일치 | 제목 자간 — `em` 계수끼리 비교 |
| 제목 | `mt-0.5` | 2 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/ScreenHeader.kt` | `Column(verticalArrangement = Arrangement.spacedBy(labelSpacing))` · `labelSpacing: Dp = DEFAULT_LABEL_SPACING` · `private val DEFAULT_LABEL_SPACING = 2.dp` | 2 | 일치 | 라벨 줄 ↔ 제목 간격 |
| 제목 | `font-family:'SF Pro Display',serif` | sans | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/ScreenHeader.kt` | `titleFamily: DesignTokens.Typography.Family = DesignTokens.Typography.Family.Sans` | sans | 일치 | 제목 서체 — 목업 `font-family` 는 1순위 `SF Pro Display`(산세리프 디스플레이 서체)이고 `serif` 는 폴백이다. 구현은 `titleFamily` 를 넘기지 않아 기본 `Family.Sans`(시스템 서체는 `_deviations.md` T3) |
| 부제 | `text-[12px]` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/ScreenHeader.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `val base = DesignTokens.Typography.style(DesignTokens.Typography.captionSm)` · `val captionSm = 12.sp` | 12 | 일치 | 부제 글자 크기 = `captionSm` |
| 부제 | `text-stone-500` | #78716C | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/ScreenHeader.kt` | `color = ink.copy(alpha = 0.55f),` · `val ink = DesignTokens.Colors.ink(area)` | #2A2723/0.55 | 허용 S5 | 부제 색 — 목업 stone-500, 구현 영역 ink 55% |
| 부제 | `mt-0.5` | 2 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/ScreenHeader.kt` | `Column(verticalArrangement = Arrangement.spacedBy(TITLE_SUBTITLE_SPACING))` · `private val TITLE_SUBTITLE_SPACING = 2.dp` | 2 | 일치 | 제목 ↔ 부제 간격 |
| 새 메모 버튼 | `px-3` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.padding(horizontal = DesignTokens.Spacing.md, vertical = ADD_VERTICAL)` | 12 | 일치 | 버튼 좌우 안쪽 여백 |
| 새 메모 버튼 | `py-1.5` | 6 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.padding(horizontal = DesignTokens.Spacing.md, vertical = ADD_VERTICAL)` · `private val ADD_VERTICAL = 6.dp` | 6 | 일치 | 버튼 상하 안쪽 여백 |
| 새 메모 버튼 | `rounded-full` | full | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.clip(CircleShape)` | full | 일치 | 버튼 모양 |
| 새 메모 버튼 | `bg-[var(--ink)]` | #2A2723 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.background(DesignTokens.Colors.ink(AREA))` | #2A2723 | 일치 | 버튼 배경 = 영역 ink |
| 새 메모 버튼 | `text-[var(--paper)]` | #F5EFE0 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `val surface = DesignTokens.Colors.surface(AREA)` · `color = surface,` | #F5EFE0 | 일치 | 버튼 글자·글리프 색 = 영역 surface(`--paper`) |
| 새 메모 버튼 | `text-[12px]` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `DesignTokens.Typography.style(DesignTokens.Typography.captionSm, FontWeight.SemiBold)` · `val captionSm = 12.sp` | 12 | 일치 | 버튼 글자 크기 = `captionSm` |
| 새 메모 버튼 | `font-semibold` | semibold | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `DesignTokens.Typography.style(DesignTokens.Typography.captionSm, FontWeight.SemiBold)` | semibold | 일치 | 버튼 글자 굵기 |
| 새 메모 버튼 | `gap-1` | 4 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.xs),` | 4 | 일치 | 글리프 ↔ 글자 간격 |
| 더하기 글리프 | `width:13px` | 13 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `modifier = Modifier.size(ADD_ICON_SIZE)` · `private val ADD_ICON_SIZE = 13.dp` | 13 | 일치 | 글리프 너비 |
| 더하기 글리프 | `height:13px` | 13 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `modifier = Modifier.size(ADD_ICON_SIZE)` · `private val ADD_ICON_SIZE = 13.dp` | 13 | 일치 | 글리프 높이 |
| 스크롤 본문 | `px-5` | 20 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `start = DesignTokens.Spacing.xl, end = DesignTokens.Spacing.xl,` · `.padding(horizontal = DesignTokens.Spacing.xl, vertical = DesignTokens.Spacing.xl),` · `.padding(horizontal = DesignTokens.Spacing.xl, vertical = DesignTokens.Spacing.sm)` | 20 | 일치 | 본문 좌우 여백 = `Spacing.xl`(일자 머리·카드·오류 줄·안내 줄이 같은 값을 각자 준다) |
| 스크롤 본문 | `pt-1` | 4 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `top = if (isFirst) DesignTokens.Spacing.xs + DesignTokens.Spacing.xs else CARD_GAP / 2 + DesignTokens.Spacing.md,` | 4+4 | 불일치 | 목록 프레임 — 본문 위 4 가 첫 일자 머리 자신의 `pt-1` 4 와 합쳐져 첫 머리 위 실효 8 이다. 구현은 `isFirst` 일 때 위 여백 `Spacing.xs + Spacing.xs`(4+4)로 한 번에 주어 실효 값(8)은 같지만 단일 수식의 값이 아니라 합이다 |
| 스크롤 본문 | `pt-1` | 4 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.padding(horizontal = DesignTokens.Spacing.xl, vertical = DesignTokens.Spacing.xl),` | 0 | 불일치 | 빈 상태·불러오는 중·오류 프레임 — 목업은 본문 위 4 에 안내 줄 `py-5` 20 이 더해져 첫 글자 위 24, 구현 `LazyColumn` 은 본문 위 여백이 없어(`contentPadding` 없음) 안내 줄 `Spacing.xl` 20 뿐이다(4 차이). 구현을 맞추거나 목업을 고쳐야 닫힌다 |
| 스크롤 본문 | `pb-6` | 24 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `bottom = if (item.id == lastId) DesignTokens.Spacing.xxl else CARD_GAP / 2,` | 24 | 일치 | 목록 프레임의 본문 아래 여백 = 마지막 카드 아래 `Spacing.xxl` |
| 스크롤 본문 | `pb-6` | 24 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.padding(horizontal = DesignTokens.Spacing.xl, vertical = DesignTokens.Spacing.xl),` | 20 | 불일치 | 빈 상태·불러오는 중·오류 프레임은 카드가 없어 안내 줄이 본문 끝이다 — 목업은 아래 24 가 안내 줄 `py-5` 20 뒤에 더해져 44, 구현은 안내 줄 아래 `Spacing.xl` 20 뿐이다(24 차이, 스크롤이 생길 때만 보인다). 구현을 맞추거나 목업을 고쳐야 닫힌다 |
| 스크롤 본문 | `space-y-2.5` | 10 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `top = CARD_GAP / 2,` · `bottom = if (item.id == lastId) DesignTokens.Spacing.xxl else CARD_GAP / 2,` · `private val CARD_GAP = 10.dp` | 10/2+10/2 | 불일치 | 카드 사이 간격이 간격 인자가 아니라 카드마다 위·아래 `CARD_GAP / 2` 5 씩이라 인접 카드 사이 실효 10(5+5) — 값은 목업과 같지만 단일 수식이 아닌 합이다. 오류 줄 ↔ 안내 줄 사이는 구현에 이 간격이 없고 오류 줄 아래 `Spacing.sm` 8 뿐이다(아래 `오류 줄` 행) |
| 첫 일자 머리 | `gap-2` | 8 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm),` | 8 | 일치 | 일자 라벨 ↔ 구분선 ↔ 개수 간격 = `Spacing.sm` |
| 첫 일자 머리 | `pt-1` | 4 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `top = if (isFirst) DesignTokens.Spacing.xs + DesignTokens.Spacing.xs else CARD_GAP / 2 + DesignTokens.Spacing.md,` | 4+4 | 불일치 | 머리 자신의 위 여백 4 는 본문 `pt-1` 4 와 합쳐 실효 8 이다(위 `스크롤 본문 pt-1` 행). 구현은 첫 머리 위 여백을 `Spacing.xs + Spacing.xs`(4+4) 한 수식으로 주어 어느 쪽이 어느 몫인지 나뉘지 않는다 |
| 일자 라벨 | `text-[10.5px]` | 10.5 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `style(DAY_HEADER_SIZE, FontWeight.SemiBold)` · `private val DAY_HEADER_SIZE = 10.5.sp` | 10.5 | 일치 | 일자 라벨 글자 크기 |
| 일자 라벨 | `tracking-[0.2em]` | 0.2em | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.copy(letterSpacing = DAY_HEADER_TRACKING)` · `private val DAY_HEADER_TRACKING = 2.1.sp` | 2.1 | 일치 | 자간 — 0.2em × 10.5 = 2.1 |
| 일자 라벨 | `text-stone-500` | #78716C | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `color = ink.copy(alpha = 0.7f),` · `val ink = DesignTokens.Colors.ink(AREA)` | #2A2723/0.7 | 허용 S5 | 일자 라벨 색 — 목업 stone-500, 구현 영역 ink 70% |
| 일자 라벨 | `font-semibold` | semibold | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `style(DAY_HEADER_SIZE, FontWeight.SemiBold)` | semibold | 일치 | 일자 라벨 굵기 |
| 일자 라벨 | `uppercase` | uppercase | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `section.title.uppercase(),` | uppercase | 일치 | 대문자 변환 |
| 일자 구분선 | `h-px` | 1 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `Box(Modifier.weight(1f).height(RULE_HEIGHT).background(DesignTokens.Colors.rule(AREA)))` · `private val RULE_HEIGHT = 1.dp` | 1 | 일치 | 구분선 두께 — 남는 폭을 채우는 1dp `Box` |
| 일자 구분선 | `bg-[var(--rule)]` | #E0D8C2 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `Box(Modifier.weight(1f).height(RULE_HEIGHT).background(DesignTokens.Colors.rule(AREA)))` | #E0D8C2 | 일치 | 구분선 색 = 영역 rule |
| 일자 개수 | `text-[10.5px]` | 10.5 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `style = DesignTokens.Typography.style(DAY_HEADER_SIZE),` | 10.5 | 일치 | 개수 글자 크기(굵기 없음) |
| 일자 개수 | `text-stone-400` | #A8A29E | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `color = ink.copy(alpha = 0.5f),` · `val ink = DesignTokens.Colors.ink(AREA)` | #2A2723/0.5 | 허용 S5 | 일자 개수 색 — 목업 stone-400, 구현 영역 ink 50% |
| 일자 개수 | `font-family:'SF Mono','Menlo',monospace` | monospace | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `style = DesignTokens.Typography.style(DAY_HEADER_SIZE),` · `family: Family = Family.Sans,` | sans | 불일치 | 목업 `.stamp` 는 고정폭 서체로 「5 ITEMS」를 그리는데 구현은 기본 산세리프 `Typography.style` 이다 — 구현을 `FontFamily.Monospace` 로 맞추거나 목업을 고쳐야 닫힌다 |
| 일자 개수 | `letter-spacing:.05em` | 0.05em | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `style = DesignTokens.Typography.style(DAY_HEADER_SIZE),` · `letterSpacing = (-0.01).em` | -0.01em | 불일치 | 목업 `.stamp` 자간 +0.05em, 구현은 `Typography.style` 기본 −0.01em |
| 음성 카드 | `rounded-2xl` | 16 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `val shape = RoundedCornerShape(DesignTokens.Radius.card)` · `val card = 16.dp` | 16 | 일치 | 카드 라운드 = `Radius.card` |
| 음성 카드 | `p-4` | 16 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.padding(DesignTokens.Spacing.lg)` | 16 | 일치 | 카드 안쪽 여백 = `Spacing.lg`(`Card` 컴포넌트를 쓰지 않고 `Column` 에 직접 준다) |
| 음성 카드 | `background:#FBF7EC` | #FBF7EC | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.background(DesignTokens.Colors.card(AREA))` | #FBF7EC | 일치 | 카드 배경 = 영역 card(목업 `.card` 클래스의 `background`) |
| 음성 카드 | `border:1px solid var(--rule)` | 1 #E0D8C2 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.border(CARD_BORDER, rule, shape)` · `private val CARD_BORDER = 1.dp` · `val rule = DesignTokens.Colors.rule(AREA)` | 1 #E0D8C2 | 일치 | 카드 보더 — 두께 1 · 색 영역 rule(목업 `.card` 클래스의 `border`) |
| 카드 메타 줄 | `gap-3` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `Arrangement.spacedBy(DesignTokens.Spacing.md), verticalAlignment = Alignment.Top,` | 12 | 일치 | 출처 묶음 ↔ 시각 간격 — `Spacer(weight 1f)` 가 사이에 끼어 간격이 양쪽에 걸리므로 폭이 모자랄 때의 최소 간격은 24 이지만 이 내용에서는 닿지 않는다 |
| 카드 메타 줄 | `mb-1.5` | 6 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.padding(bottom = META_BOTTOM)` · `private val META_BOTTOM = 6.dp` | 6 | 일치 | 메타 줄 ↔ 본문 간격 |
| 출처 묶음 | `gap-1.5` | 6 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `Row(horizontalArrangement = Arrangement.spacedBy(SOURCE_GAP), verticalAlignment = Alignment.CenterVertically)` · `private val SOURCE_GAP = 6.dp` | 6 | 일치 | 출처 점 ↔ 출처 라벨 간격 |
| 숏컷 출처 점 | `w-1.5` | 6 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.size(SOURCE_DOT_SIZE)` · `private val SOURCE_DOT_SIZE = 6.dp` | 6 | 일치 | 점 너비 |
| 숏컷 출처 점 | `h-1.5` | 6 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.size(SOURCE_DOT_SIZE)` · `private val SOURCE_DOT_SIZE = 6.dp` | 6 | 일치 | 점 높이 |
| 숏컷 출처 점 | `rounded-full` | full | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.background(if (isShortcut) accent else ink.copy(alpha = 0.55f), CircleShape)` | full | 일치 | 점 원형 |
| 숏컷 출처 점 | `bg-[var(--warm)]` | #B6855E | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.background(if (isShortcut) accent else ink.copy(alpha = 0.55f), CircleShape)` · `val accent = DesignTokens.Colors.accent(AREA)` | #B6855E | 일치 | 숏컷 출처 점 색 = 영역 accent |
| 숏컷 출처 라벨 | `text-[10.5px]` | 10.5 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `style(DAY_HEADER_SIZE, FontWeight.SemiBold)` · `private val DAY_HEADER_SIZE = 10.5.sp` | 10.5 | 일치 | 출처 라벨 글자 크기(일자 머리와 같은 상수) |
| 숏컷 출처 라벨 | `uppercase` | uppercase | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `item.source.displayName.uppercase(),` | uppercase | 일치 | 대문자 변환 |
| 숏컷 출처 라벨 | `tracking-wider` | 0.05em | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.copy(letterSpacing = SOURCE_TRACKING)` · `private val SOURCE_TRACKING = 0.5.sp` | 0.5 | 일치 | 자간 — Tailwind `tracking-wider` 0.05em × 10.5 = 0.525 → 0.1sp 단위로 0.5 |
| 숏컷 출처 라벨 | `font-semibold` | semibold | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `style(DAY_HEADER_SIZE, FontWeight.SemiBold)` | semibold | 일치 | 출처 라벨 굵기 |
| 숏컷 출처 라벨 | `text-[var(--warm)]` | #B6855E | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `color = if (isShortcut) accent else ink.copy(alpha = 0.7f),` · `val accent = DesignTokens.Colors.accent(AREA)` | #B6855E | 일치 | 숏컷 출처 라벨 색 = 영역 accent |
| 카드 시각 | `text-[11px]` | 11 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `style = DesignTokens.Typography.style(DesignTokens.Typography.captionXs), color = ink.copy(alpha = 0.55f),` · `val captionXs = 11.sp` | 11 | 일치 | 시각 글자 크기 = `captionXs` |
| 카드 시각 | `text-stone-400` | #A8A29E | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `style = DesignTokens.Typography.style(DesignTokens.Typography.captionXs), color = ink.copy(alpha = 0.55f),` · `val ink = DesignTokens.Colors.ink(AREA)` | #2A2723/0.55 | 허용 S5 | 시각 색 — 목업 stone-400, 구현 영역 ink 55% |
| 카드 시각 | `font-family:'SF Mono','Menlo',monospace` | monospace | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `style = DesignTokens.Typography.style(DesignTokens.Typography.captionXs), color = ink.copy(alpha = 0.55f),` · `family: Family = Family.Sans,` | sans | 불일치 | 목업 `.stamp` 는 고정폭 서체로 「14:08」을 그리는데 구현은 기본 산세리프다 — 구현을 `FontFamily.Monospace` 로 맞추거나 목업을 고쳐야 닫힌다 |
| 카드 시각 | `letter-spacing:.05em` | 0.05em | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `style = DesignTokens.Typography.style(DesignTokens.Typography.captionXs), color = ink.copy(alpha = 0.55f),` · `letterSpacing = (-0.01).em` | -0.01em | 불일치 | 목업 `.stamp` 자간 +0.05em, 구현은 `Typography.style` 기본 −0.01em |
| 카드 본문 | `text-[15px]` | 15 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `style = DesignTokens.Typography.style(DesignTokens.Typography.bodyLg).copy(lineHeight = BODY_LINE_HEIGHT),` · `val bodyLg = 15.sp` | 15 | 일치 | 본문 글자 크기 = `bodyLg` |
| 카드 본문 | `leading-relaxed` | 1.625 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.copy(lineHeight = BODY_LINE_HEIGHT)` · `private val BODY_LINE_HEIGHT = 1.625.em` | 1.625 | 일치 | 본문 줄 높이 = 글자 크기의 1.625배 |
| 음성 부가 줄 | `mt-2.5` | 10 | — | — | — | 불일치 | 구현 `ScratchpadCard` 에 이 줄이 없다 — 구현 모델 `ScratchpadItem` 은 `text`·`source`·`capturedAt` 뿐이라 음성 인식 결과(PRD-4 AC3 의 STT 결과)도 「분류 →」 링크도 그리지 않는다(분류는 모든 카드의 이동 칩 줄이 맡는다). 줄을 구현하거나 목업에서 빼야 닫힌다 |
| 음성 부가 줄 | `pt-2.5` | 10 | — | — | — | 불일치 | 구현 `ScratchpadCard` 에 이 줄이 없다(`ScratchpadItem` 에 음성 인식 결과 필드가 없고 분류는 이동 칩 줄이 맡는다) |
| 음성 부가 줄 | `border-t` | top 1 | — | — | — | 불일치 | 구현 `ScratchpadCard` 에 이 줄이 없다(`ScratchpadItem` 에 음성 인식 결과 필드가 없고 분류는 이동 칩 줄이 맡는다) |
| 음성 부가 줄 | `border-[var(--rule)]` | #E0D8C2 | — | — | — | 불일치 | 구현 `ScratchpadCard` 에 이 줄이 없다(`ScratchpadItem` 에 음성 인식 결과 필드가 없고 분류는 이동 칩 줄이 맡는다) |
| 음성 인식 메모 | `text-[11px]` | 11 | — | — | — | 불일치 | 구현 `ScratchpadCard` 에 이 줄이 없다(`ScratchpadItem` 에 음성 인식 결과 필드가 없고 분류는 이동 칩 줄이 맡는다) |
| 음성 인식 메모 | `text-stone-500` | #78716C | — | — | — | 불일치 | 구현 `ScratchpadCard` 에 이 줄이 없다(`ScratchpadItem` 에 음성 인식 결과 필드가 없고 분류는 이동 칩 줄이 맡는다) |
| 분류 링크 | `text-[11px]` | 11 | — | — | — | 불일치 | 구현 `ScratchpadCard` 에 이 줄이 없다(`ScratchpadItem` 에 음성 인식 결과 필드가 없고 분류는 이동 칩 줄이 맡는다) |
| 분류 링크 | `font-semibold` | semibold | — | — | — | 불일치 | 구현 `ScratchpadCard` 에 이 줄이 없다(`ScratchpadItem` 에 음성 인식 결과 필드가 없고 분류는 이동 칩 줄이 맡는다) |
| 분류 링크 | `text-[var(--ink)]/70` | #2A2723/0.7 | — | — | — | 불일치 | 구현 `ScratchpadCard` 에 이 줄이 없다(`ScratchpadItem` 에 음성 인식 결과 필드가 없고 분류는 이동 칩 줄이 맡는다) |
| 메모 카드 | `rounded-2xl` | 16 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `val shape = RoundedCornerShape(DesignTokens.Radius.card)` · `val card = 16.dp` | 16 | 일치 | 카드 라운드 = `Radius.card` |
| 메모 카드 | `p-4` | 16 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.padding(DesignTokens.Spacing.lg)` | 16 | 일치 | 카드 안쪽 여백 = `Spacing.lg`(`Card` 컴포넌트를 쓰지 않고 `Column` 에 직접 준다) |
| 메모 카드 | `background:#FBF7EC` | #FBF7EC | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.background(DesignTokens.Colors.card(AREA))` | #FBF7EC | 일치 | 카드 배경 = 영역 card(목업 `.card` 클래스의 `background`) |
| 메모 카드 | `border:1px solid var(--rule)` | 1 #E0D8C2 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.border(CARD_BORDER, rule, shape)` · `private val CARD_BORDER = 1.dp` · `val rule = DesignTokens.Colors.rule(AREA)` | 1 #E0D8C2 | 일치 | 카드 보더 — 두께 1 · 색 영역 rule(목업 `.card` 클래스의 `border`) |
| 탭 입력 출처 점 | `w-1.5` | 6 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.size(SOURCE_DOT_SIZE)` · `private val SOURCE_DOT_SIZE = 6.dp` | 6 | 일치 | 점 너비 |
| 탭 입력 출처 점 | `h-1.5` | 6 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.size(SOURCE_DOT_SIZE)` · `private val SOURCE_DOT_SIZE = 6.dp` | 6 | 일치 | 점 높이 |
| 탭 입력 출처 점 | `rounded-full` | full | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.background(if (isShortcut) accent else ink.copy(alpha = 0.55f), CircleShape)` | full | 일치 | 점 원형 |
| 탭 입력 출처 점 | `bg-stone-500` | #78716C | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.background(if (isShortcut) accent else ink.copy(alpha = 0.55f), CircleShape)` · `val ink = DesignTokens.Colors.ink(AREA)` | #2A2723/0.55 | 불일치 | 탭 내 입력 점 색 — 목업 stone-500 `#78716C`, 구현 영역 ink 55%. `_deviations.md` S5 의 대상 자리 목록에 이 점이 없어 허용되지 않는다(S5 는 부제·일자 라벨·일자 개수·시각·빈 상태 안내 다섯 자리만 덮는다) |
| 탭 입력 출처 라벨 | `text-[10.5px]` | 10.5 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `style(DAY_HEADER_SIZE, FontWeight.SemiBold)` · `private val DAY_HEADER_SIZE = 10.5.sp` | 10.5 | 일치 | 출처 라벨 글자 크기 |
| 탭 입력 출처 라벨 | `uppercase` | uppercase | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `item.source.displayName.uppercase(),` | uppercase | 일치 | 대문자 변환 |
| 탭 입력 출처 라벨 | `tracking-wider` | 0.05em | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.copy(letterSpacing = SOURCE_TRACKING)` · `private val SOURCE_TRACKING = 0.5.sp` | 0.5 | 일치 | 자간 — 0.05em × 10.5 = 0.525 → 0.5 |
| 탭 입력 출처 라벨 | `font-semibold` | semibold | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `style(DAY_HEADER_SIZE, FontWeight.SemiBold)` | semibold | 일치 | 출처 라벨 굵기 |
| 탭 입력 출처 라벨 | `text-stone-600` | #57534E | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `color = if (isShortcut) accent else ink.copy(alpha = 0.7f),` · `val ink = DesignTokens.Colors.ink(AREA)` | #2A2723/0.7 | 불일치 | 탭 내 입력 라벨 색 — 목업 stone-600 `#57534E`, 구현 영역 ink 70%. `_deviations.md` S5 가 이 자리를 대상이 아니라고 명시한다(다크 목업도 stone 으로 그려 사유가 서지 않는다) — 구현을 `#57534E` 로 맞추거나 목업을 영역 ink 투명도로 바꿔야 닫힌다 |
| 분류 칩 줄 | `mt-3` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `Modifier.padding(top = DesignTokens.Spacing.md),` | 12 | 일치 | 본문 ↔ 칩 줄 간격 |
| 분류 칩 줄 | `gap-1.5` | 6 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `horizontalArrangement = Arrangement.spacedBy(CHIP_GAP),` · `private val CHIP_GAP = 6.dp` | 6 | 일치 | 칩 사이 간격 |
| 분류 칩 | `px-2.5` | 10 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.padding(horizontal = CHIP_HORIZONTAL, vertical = DesignTokens.Spacing.xs)` · `private val CHIP_HORIZONTAL = 10.dp` | 10 | 일치 | 칩 좌우 안쪽 여백 |
| 분류 칩 | `py-1` | 4 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.padding(horizontal = CHIP_HORIZONTAL, vertical = DesignTokens.Spacing.xs)` | 4 | 일치 | 칩 상하 안쪽 여백 = `Spacing.xs` |
| 분류 칩 | `rounded-full` | full | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.clip(CircleShape)` | full | 일치 | 칩 모양 |
| 분류 칩 | `bg-white/60` | #FFFFFF/0.6 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `val chipFill = (if (isSystemInDarkTheme()) DesignTokens.Colors.card(AREA) else Color.White)` · `.copy(alpha = CHIP_FILL_OPACITY)` · `private const val CHIP_FILL_OPACITY = 0.6f` | #FFFFFF/0.6 | 일치 | 칩 배경 — 라이트 흰색 60%(다크는 영역 card 60%) |
| 분류 칩 | `border` | 1 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.border(CHIP_BORDER, rule, CircleShape)` · `private val CHIP_BORDER = 1.dp` | 1 | 일치 | 칩 보더 두께 |
| 분류 칩 | `border-[var(--rule)]` | #E0D8C2 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.border(CHIP_BORDER, rule, CircleShape)` · `val rule = DesignTokens.Colors.rule(AREA)` | #E0D8C2 | 일치 | 칩 보더 색 = 영역 rule |
| 분류 칩 | `text-[11px]` | 11 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `DesignTokens.Typography.style(DesignTokens.Typography.captionXs, FontWeight.Medium)` · `val captionXs = 11.sp` | 11 | 일치 | 칩 글자 크기 = `captionXs` |
| 분류 칩 | `font-medium` | medium | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `DesignTokens.Typography.style(DesignTokens.Typography.captionXs, FontWeight.Medium)` | medium | 일치 | 칩 글자 굵기 |
| 이후 일자 머리 | `gap-2` | 8 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm),` | 8 | 일치 | 일자 라벨 ↔ 구분선 ↔ 개수 간격 = `Spacing.sm` |
| 이후 일자 머리 | `pt-3` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `top = if (isFirst) DesignTokens.Spacing.xs + DesignTokens.Spacing.xs else CARD_GAP / 2 + DesignTokens.Spacing.md,` · `private val CARD_GAP = 10.dp` | 10/2+12 | 불일치 | 둘째 이후 일자 머리 위 여백이 `CARD_GAP / 2 + Spacing.md`(5+12) 한 수식이다 — 앞 카드 아래 5 와 합쳐 앞 카드 ↔ 머리 실효 22 로 목업(`space-y-2.5` 10 + `pt-3` 12)과 같지만 단일 수식의 값이 아니라 합이다 |
| 스와이프 행 틀 | `rounded-2xl` | 16 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/SwipeToDelete.kt` · `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `modifier = modifier.clip(shape)` · `val shape = RoundedCornerShape(DesignTokens.Radius.card)` · `val card = 16.dp` | 16 | 일치 | 스와이프 행 틀 라운드 — 호출부가 카드와 같은 `Radius.card` 모양을 넘겨 `clip` |
| 삭제 패널 | `w-[74px]` | 74 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/SwipeToDelete.kt` | `Modifier.width(ACTION_WIDTH).fillMaxHeight(),` · `private val ACTION_WIDTH = 74.dp` | 74 | 일치 | 삭제 패널 너비 |
| 삭제 패널 | `bg-[#9C3F2D]` | #9C3F2D | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/SwipeToDelete.kt` | `Modifier.fillMaxSize().background(DesignTokens.Colors.destructive(area)),` | #9C3F2D | 일치 | 패널 채움 = 영역 destructive(임시공간 라이트 `#9C3F2D`) |
| 삭제 패널 | `gap-1` | 4 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/SwipeToDelete.kt` | `Arrangement.spacedBy(DesignTokens.Spacing.xs, Alignment.CenterVertically)` | 4 | 일치 | 글리프 ↔ 라벨 간격 |
| 삭제 패널 | `text-white` | #FFFFFF | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/SwipeToDelete.kt` | `tint = Color.White,` · `color = Color.White,` | #FFFFFF | 일치 | 글리프·라벨 색 = 흰색 |
| 삭제 글리프 | `width:18px` | 18 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/SwipeToDelete.kt` | `modifier = Modifier.size(TRASH_ICON_SIZE),` · `private val TRASH_ICON_SIZE = 18.dp` | 18 | 일치 | 휴지통 글리프 너비 |
| 삭제 글리프 | `height:18px` | 18 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/SwipeToDelete.kt` | `modifier = Modifier.size(TRASH_ICON_SIZE),` · `private val TRASH_ICON_SIZE = 18.dp` | 18 | 일치 | 휴지통 글리프 높이 |
| 삭제 라벨 | `text-[12px]` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/SwipeToDelete.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `DesignTokens.Typography.style(DesignTokens.Typography.captionSm, FontWeight.SemiBold)` · `val captionSm = 12.sp` | 12 | 일치 | 삭제 라벨 크기 = `captionSm` |
| 삭제 라벨 | `font-semibold` | semibold | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/SwipeToDelete.kt` | `DesignTokens.Typography.style(DesignTokens.Typography.captionSm, FontWeight.SemiBold)` | semibold | 일치 | 삭제 라벨 굵기 |
| 스와이프된 카드 | `rounded-2xl` | 16 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `val shape = RoundedCornerShape(DesignTokens.Radius.card)` · `val card = 16.dp` | 16 | 일치 | 카드 라운드 = `Radius.card` |
| 스와이프된 카드 | `p-4` | 16 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.padding(DesignTokens.Spacing.lg)` | 16 | 일치 | 카드 안쪽 여백 = `Spacing.lg`(`Card` 컴포넌트를 쓰지 않고 `Column` 에 직접 준다) |
| 스와이프된 카드 | `background:#FBF7EC` | #FBF7EC | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.background(DesignTokens.Colors.card(AREA))` | #FBF7EC | 일치 | 카드 배경 = 영역 card(목업 `.card` 클래스의 `background`) |
| 스와이프된 카드 | `border:1px solid var(--rule)` | 1 #E0D8C2 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.border(CARD_BORDER, rule, shape)` · `private val CARD_BORDER = 1.dp` · `val rule = DesignTokens.Colors.rule(AREA)` | 1 #E0D8C2 | 일치 | 카드 보더 — 두께 1 · 색 영역 rule(목업 `.card` 클래스의 `border`) |
| 빈 상태 안내 | `py-5` | 20 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.padding(horizontal = DesignTokens.Spacing.xl, vertical = DesignTokens.Spacing.xl),` | 20 | 일치 | 안내 줄 상하 여백 = `Spacing.xl` |
| 빈 상태 안내 | `text-[14px]` | 14 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `style = DesignTokens.Typography.style(DesignTokens.Typography.body)` · `val body = 14.sp` | 14 | 일치 | 안내 글자 크기 = `body` |
| 빈 상태 안내 | `text-stone-500` | #78716C | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `color = ink.copy(alpha = 0.55f),` · `val ink = DesignTokens.Colors.ink(AREA)` | #2A2723/0.55 | 허용 S5 | 안내 색 — 목업 stone-500, 구현 영역 ink 55% |
| 빈 상태 안내 | `leading-relaxed` | 1.625 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.copy(lineHeight = BODY_LINE_HEIGHT)` · `private val BODY_LINE_HEIGHT = 1.625.em` | 1.625 | 일치 | 안내 줄 높이 = 글자 크기의 1.625배 |
| 로딩 안쪽 | `py-5` | 20 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.padding(horizontal = DesignTokens.Spacing.xl, vertical = DesignTokens.Spacing.xl),` | 20 | 일치 | 진행 표시 상하 여백 — 안내 줄과 같은 `Box`(`Alignment.Center`) |
| 오류 줄 | `text-[11px]` | 11 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `style = DesignTokens.Typography.style(DesignTokens.Typography.captionXs), color = DesignTokens.Colors.destructive(AREA),` · `val captionXs = 11.sp` | 11 | 일치 | 오류 글자 크기 = `captionXs` |
| 오류 줄 | `text-[#9C3F2D]` | #9C3F2D | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `color = DesignTokens.Colors.destructive(AREA),` | #9C3F2D | 일치 | 오류 글자 색 = 영역 destructive |
| 오류 줄 | — | 0 | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `.padding(horizontal = DesignTokens.Spacing.xl, vertical = DesignTokens.Spacing.sm)` | 8 | 불일치 | 구현은 오류 줄 위·아래에 `Spacing.sm` 8 을 두는데 목업 오류 줄에는 여백 클래스가 없고 앞뒤 간격은 본문 `space-y-2.5` 10 뿐이다 — 오류 줄 ↔ 안내 줄 실효 간격이 구현 8+(안내 `py-5` 20), 목업 10+20. 구현을 맞추거나 목업을 고쳐야 닫힌다 |
| — | — | — | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/AreaLabel.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `Box(Modifier.size(dotSize).background(accent, shape))` · `val dotSize: Dp = 6.dp` · `internal val dotGap: Dp = 6.dp` | 6 | 목업 대기 | 영역 라벨의 점 옵션 — 이 화면은 `ScreenHeader` 의 `labelShowsDot` 를 켜지 않고 목업 라벨도 점이 없다 |

## 표 S — 요소 순서·유무 (`screen-scratchpad`) · 15행

행 순서가 목업 화면의 위 → 아래 순서다(목록 프레임 → 빈 상태 → 불러오는 중 → 오류, 마지막은 구현만 그리는 자리).

| # | 목업 요소 | 목업 인용 | 구현 파일 | 구현 인용 | 판정 | 근거 |
|---|---|---|---|---|---|---|
| 1 | 헤더(영역 라벨 → 미분류 배지, 제목, 부제; 우측 끝 새 메모 버튼) | `<!-- header -->` | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `ScreenHeader( area = AREA,` | 일치 | `ScreenHeader` 가 왼쪽에 영역 라벨 줄(라벨 → `labelAccessory` 배지) 위 · 제목 · 부제 아래, `trailing` 이 오른쪽 끝(`Spacer(weight 1f)` 뒤) |
| 2 | 미분류 배지 | `stamp">12</span>` | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `labelAccessory = {` | 일치 | 영역 라벨 바로 뒤. 구현은 개수가 0 이어도 배지를 그린다(목업 빈 상태 프레임도 배지 `0`) |
| 3 | 새 메모 버튼 | `<path d="M12 5v14M5 12h14"/>` | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `trailing = { AddButton(onClick = { showsAddSheet = true }) },` | 일치 | 헤더 오른쪽의 알약 버튼(더하기 글리프 → 「새 메모」) — 누르면 추가 시트(`ScratchpadAddSheet.kt` — 목업 없음) |
| 4 | 일자 머리(오늘) | `<!-- group: today -->` | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `DayHeader(section = section, isFirst = index == 0)` | 일치 | 목록 맨 위(오류 줄 다음) — 일자 라벨 → 구분선(`weight(1f)`) → 「N ITEMS」. 항목이 있을 때만 |
| 5 | 카드 메타 줄(출처 점 → 출처 라벨, 우측 시각) | `<!-- voice item -->` | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `Spacer(Modifier.weight(1f))` | 일치 | 카드 맨 위 — 출처 점 → 라벨 왼쪽, 시각 오른쪽 끝 |
| 6 | 카드 본문 | `윤정한테 다음 주 화요일 미팅 가능한지` | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `item.text,` | 일치 | 메타 줄 아래 |
| 7 | 음성 부가 줄(인식 메모 · 분류 링크) | `한·영 혼용 자동 인식` | — | — | 불일치 | 목업은 음성 항목 본문 아래 구분선과 함께 인식 메모(「한·영 혼용 자동 인식」)와 「분류 →」 링크를 그리지만 구현 `ScratchpadCard` 에는 이 줄이 없다(`ScratchpadItem` 에 음성 인식 결과 필드가 없다) |
| 8 | 분류 이동 칩 줄 | `→ 개인</button>` | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `ScratchpadMoveTarget.entries.forEach { target ->` | 불일치 | 목업은 한 카드 아래에만 칩 세 개(개인 → 루틴 → 다짐)를 그리지만 구현은 모든 카드 아래에 네 개를 열거형 선언 순(개인 · 회사 · 다짐 · 루틴)으로 그린다 — 칩 구성(회사 유무)·순서(루틴 ↔ 다짐)가 다르다. 구현을 맞추거나 목업을 고쳐야 닫힌다 |
| 9 | 탭 내 입력 카드 | `<!-- text quick add -->` | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `ScratchpadCard(item = item, onMove = { target -> onMove(item, target) })` | 일치 | 출처만 다른 같은 카드 — 메타 줄 → 본문. 일자 그룹 안 카드는 시각 내림차순(`ScratchpadSections.group`) |
| 10 | 일자 머리(어제) | `<!-- group: yesterday -->` | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `sections.forEachIndexed { index, section ->` | 일치 | 일자마다 머리 → 카드들, 최신 일자가 먼저 |
| 11 | 스와이프된 행 | `<!-- 스와이프된 행` | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `SwipeToDelete( area = AREA,` | 일치 | 행을 왼쪽으로 밀면 오른쪽에 destructive 패널(휴지통 → 「삭제」)이 드러난다(`dismissDirection == EndToStart` 일 때만 그린다) |
| 12 | 빈 상태 안내 | `분류할 메모가 없습니다. 떠오르는 대로 새 메모에 던져두세요.</p>` | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `if (state.items.isEmpty()) {` | 일치 | 항목이 없으면 일자 그룹·카드 대신 안내 한 줄(`else` 가지가 일자 그룹·카드를 그린다) |
| 13 | 불러오는 중 진행 표시 | `<span class="spinner animate-spin"></span>` | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `CircularProgressIndicator(color = DesignTokens.Colors.accent(AREA))` | 일치 | 안내 자리에 진행 표시 하나(가운데 정렬) — 크기·두께는 시스템이 정하며 목업 주석도 「시스템이 정한다」고 적는다(`.spinner` 의 20×20 은 측정 대상이 아니다) |
| 14 | 오류 줄 | `<!-- 오류 줄` | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `state.errorMessage?.let { message ->` | 일치 | 목록 맨 위(일자 그룹·안내 줄 앞)에 오류 한 줄 — 오류 문자열이 있을 때만 |
| 15 | 당겨서 새로고침 | — | `android/app/src/main/java/com/dlddu/pocketaide/scratchpad/ScratchpadScreen.kt` | `PullToRefreshBox(` | 목업 대기 | 목록을 아래로 당겨 새로고침하는 표시(`PullToRefreshBox`)는 구현만 그리고 목업 어느 프레임에도 없다 |

## 표 E — 요소 (`screen-todo-work`) · 41행

| 요소 | 목업 선택 인용 |
|---|---|
| 영역 띠 | `absolute top-0 inset-x-0 h-[3px] bg-[var(--slate)] z-10` |
| 헤더 행 | `absolute top-[54px] inset-x-0 px-5 pt-3 pb-3 z-20 bg-[var(--bg)]/95` |
| 라벨 줄 | `flex items-center gap-1.5 mb-1` |
| 라벨 점 | `w-2 h-2 bg-[var(--slate)]` |
| 영역 라벨 | `text-[11px] uppercase tracking-[0.22em] text-[var(--slate)] font-bold stamp` |
| 제목 | `text-[28px] font-bold tracking-tight` |
| 요약 줄 | `text-[12px] text-stone-500 mt-0.5` |
| 추가 버튼 | `w-10 h-10 bg-[var(--slate)] text-white grid place-items-center active:scale-95` |
| 글리프 18 (추가 · 삭제) | `style=width:18px;height:18px` |
| 검색 필드 | `mt-3 flex items-center gap-2 bg-white border border-[var(--rule)] px-3 py-2 rounded-md` |
| 검색 돋보기 | `text-stone-400` |
| 검색 자리표시 | `text-[13px] text-stone-400` |
| 스크롤 본문 | `absolute top-[210px] bottom-[88px] inset-x-0 overflow-y-auto scroll px-5 pt-2 pb-6 space-y-1.5` |
| 첫 섹션 머리 | `flex items-center gap-2 pt-1 pb-1.5` |
| 기한 섹션 막대 | `w-1 h-3 bg-[#C2554F]` |
| 섹션 제목 | `text-[12px] font-bold tracking-wide stamp uppercase` |
| 섹션 구분선 | `flex-1 h-px bg-[var(--rule)]` |
| 급한 행 카드 | `bg-white border-l-[3px] border-l-[#C2554F] border-y border-r border-[var(--rule)] p-3.5 flex items-start gap-3` |
| 체크 | `check w-5 h-5 grid place-items-center mt-0.5 shrink-0` |
| 급한 행 제목 | `text-[15px] leading-snug font-medium` |
| 메타 줄 | `flex items-center gap-3 mt-1.5 text-[11px] text-stone-500 stamp uppercase` |
| 메타 구분점 | `text-stone-300` |
| 이후 섹션 머리 | `flex items-center gap-2 pt-3 pb-1.5` |
| 열린 섹션 막대 | `w-1 h-3 bg-[var(--slate)]` |
| 행 카드 | `bg-white border border-[var(--rule)] p-3.5 flex items-start gap-3` |
| 행 제목 | `text-[15px] leading-snug` |
| 흐린 섹션 막대 | `w-1 h-3 bg-stone-400` |
| 백로그 섹션 제목 | `text-[12px] font-bold tracking-wide stamp uppercase text-stone-500` |
| 삭제 패널 | `absolute inset-y-0 right-0 w-[74px] bg-[#9C3F2D] flex flex-col items-center justify-center gap-1 text-white` |
| 삭제 라벨 | `text-[12px] font-semibold` |
| 스와이프된 카드 | `relative -translate-x-[74px] bg-white border border-[var(--rule)] p-3.5 flex items-start gap-3` |
| 완료 섹션 제목 | `text-[12px] font-bold tracking-wide stamp uppercase text-stone-400` |
| 완료 카드 | `bg-white/50 border border-[var(--rule)] p-3.5 flex items-start gap-3 opacity-60` |
| 완료 체크 | `check done w-5 h-5 grid place-items-center mt-0.5 shrink-0` |
| 체크마크 글리프 | `style=width:12px;height:12px` |
| 완료 행 제목 | `text-[15px] leading-snug line-through decoration-stone-400` |
| 분리 안내 상자 | `mt-4 p-3 border border-dashed border-[var(--slate)]/40 rounded-md text-[11.5px] text-stone-500 leading-relaxed` |
| 분리 안내 머리 | `font-bold text-[var(--slate)] stamp` |
| 빈 상태 안내 | `py-5 text-[14px] text-stone-500 leading-relaxed` |
| 로딩 안쪽 | `py-5 flex justify-center` |
| 오류 줄 | `text-[11px] text-[#9C3F2D]` |

## 표 M — 수치 (`screen-todo-work`) · 165행

| 요소 | 목업 인용 | 목업 값 | 구현 파일 | 구현 인용 | 구현 값 | 판정 | 근거 |
|---|---|---|---|---|---|---|---|
| 영역 띠 | `top-0` | 0 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `Box(Modifier.fillMaxWidth().height(AREA_STRIP_HEIGHT).background(DesignTokens.Colors.accent(tone)))` | 0 | 일치 | 띠는 헤더 위 `Column` 의 첫 자식이라 화면 맨 위(오프셋 없음)에 붙는다 |
| 영역 띠 | `h-[3px]` | 3 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `.height(AREA_STRIP_HEIGHT)` · `private val AREA_STRIP_HEIGHT = 3.dp` | 3 | 일치 | 띠 두께 |
| 영역 띠 | `bg-[var(--slate)]` | #355577 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `.background(DesignTokens.Colors.accent(tone))` | #355577 | 일치 | 띠 색 = 영역 accent |
| 헤더 행 | `px-5` | 20 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/ScreenHeader.kt` · `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `start = DesignTokens.Spacing.xl, end = DesignTokens.Spacing.xl,` | 20 | 일치 | 좌우 여백 — 제목 줄(`ScreenHeader`)과 검색 필드가 각자 `Spacing.xl` 을 준다 |
| 헤더 행 | `pt-3` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/ScreenHeader.kt` | `top = DesignTokens.Spacing.md,` | 12 | 일치 | 헤더 위 여백 = `Spacing.md` |
| 헤더 행 | `pb-3` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `.padding(start = DesignTokens.Spacing.xl, end = DesignTokens.Spacing.xl, bottom = DesignTokens.Spacing.md)` | 12 | 일치 | 목업의 `pb-3` 은 헤더 안쪽 맨 끝(검색 필드 아래)이다 — 구현은 검색 필드의 아래 여백 `Spacing.md` |
| 헤더 행 | `bg-[var(--bg)]/95` | #EEF2F8/0.95 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `Box(Modifier.fillMaxSize().background(DesignTokens.Colors.surface(tone))) {` | #EEF2F8 | 허용 S9 | 헤더는 스크롤 목록 위의 고정 형제라 가릴 목록이 없어 바탕을 깔지 않는다 — 헤더 자리는 화면 바탕 `surface`(회사 라이트 `#EEF2F8`) |
| 라벨 줄 | `gap-1.5` | 6 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/AreaLabel.kt` | `horizontalArrangement = Arrangement.spacedBy(AreaLabelDefaults.dotGap),` · `internal val dotGap: Dp = 6.dp` | 6 | 일치 | 라벨 점 ↔ 라벨 글자 간격 = `AreaLabelDefaults.dotGap` |
| 라벨 줄 | `mb-1` | 4 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/ScreenHeader.kt` | `labelSpacing = DesignTokens.Spacing.xs,` · `Column(verticalArrangement = Arrangement.spacedBy(labelSpacing))` · `labelSpacing: Dp = DEFAULT_LABEL_SPACING` · `private val DEFAULT_LABEL_SPACING = 2.dp` | 4 | 일치 | 라벨 줄 ↔ 제목 간격 — 이 화면은 `labelSpacing` 에 `Spacing.xs` 를 넘긴다(`ScreenHeader` 기본 2 를 덮는다) |
| 라벨 점 | `w-2` | 8 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/AreaLabel.kt` | `labelDotSize = LABEL_DOT_SIZE,` · `private val LABEL_DOT_SIZE = 8.dp` · `Box(Modifier.size(dotSize).background(accent, shape))` · `val dotSize: Dp = 6.dp` | 8 | 일치 | 점 너비 — 이 화면은 `labelDotSize` 에 8dp 를 넘긴다(`AreaLabelDefaults.dotSize` 기본 6 을 덮는다) |
| 라벨 점 | `h-2` | 8 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/AreaLabel.kt` | `labelDotSize = LABEL_DOT_SIZE,` · `private val LABEL_DOT_SIZE = 8.dp` · `Box(Modifier.size(dotSize).background(accent, shape))` | 8 | 일치 | 점 높이 |
| 라벨 점 | `bg-[var(--slate)]` | #355577 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/AreaLabel.kt` | `Box(Modifier.size(dotSize).background(accent, shape))` · `val accent = DesignTokens.Colors.accent(area)` | #355577 | 일치 | 점 색 = 영역 accent(모양 `Square` 는 `labelDotShape = area.headerDotShape`) |
| 영역 라벨 | `font-bold` | bold | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/AreaLabel.kt` | `DesignTokens.Typography.style(DesignTokens.Typography.captionXs, FontWeight.Bold)` | bold | 일치 | 라벨 굵기 |
| 영역 라벨 | `font-family:'SF Mono','Menlo',monospace` | monospace | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/AreaLabel.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `DesignTokens.Typography.style(DesignTokens.Typography.captionXs, FontWeight.Bold)` · `family: Family = Family.Sans,` | sans | 불일치 | 목업 `.stamp` 는 「WORK」를 고정폭 서체로 그리는데 구현 `AreaLabel` 은 `Typography.style` 기본 산세리프(`Family.Sans`)다 — `AreaLabel` 에 서체 인자가 없다. 구현을 맞추거나 목업을 고쳐야 닫힌다 |
| 영역 라벨 | `text-[11px]` | 11 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/AreaLabel.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `DesignTokens.Typography.style(DesignTokens.Typography.captionXs, FontWeight.Bold)` · `val captionXs = 11.sp` | 11 | 일치 | 라벨 글자 크기 = `captionXs` |
| 영역 라벨 | `text-[var(--slate)]` | #355577 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/AreaLabel.kt` | `color = accent,` · `val accent = DesignTokens.Colors.accent(area)` | #355577 | 일치 | 라벨 색 = 영역 accent |
| 영역 라벨 | `tracking-[0.22em]` | 0.22em | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/AreaLabel.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/ScreenHeader.kt` | `.copy(letterSpacing = tracking)` · `val tracking: TextUnit = 2.4.sp` · `labelTracking: TextUnit = AreaLabelDefaults.tracking` | 2.4 | 일치 | 자간 — 0.22em × 11 = 2.42 → 소수 첫째 자리 2.4. 이 화면은 `labelTracking` 을 넘기지 않아 `AreaLabel` 기본 2.4sp 다(같은 요소의 `.stamp` 자간 선언은 이 유틸리티가 덮어 재지 않는다) |
| 영역 라벨 | `uppercase` | uppercase | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/AreaLabel.kt` | `(text ?: AreaLabelDefaults.text(area)).uppercase()` | uppercase | 일치 | 대문자 변환 |
| 제목 | `text-[28px]` | 28 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/ScreenHeader.kt` | `titleSize = TITLE_SIZE,` · `private val TITLE_SIZE = 28.sp` · `titleSize: TextUnit = DEFAULT_TITLE_SIZE` · `private val DEFAULT_TITLE_SIZE = 24.sp` | 28 | 일치 | 제목 크기 — 이 화면은 `titleSize` 에 28sp 를 넘긴다(`ScreenHeader` 기본 24 를 덮는다) |
| 제목 | `font-bold` | bold | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/ScreenHeader.kt` | `DesignTokens.Typography.style(titleSize, FontWeight.Bold, titleFamily)` | bold | 일치 | 제목 굵기 |
| 제목 | `tracking-tight` | -0.025em | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/ScreenHeader.kt` | `.copy(letterSpacing = TITLE_TRACKING)` · `private val TITLE_TRACKING = (-0.025).em` | -0.025em | 일치 | 제목 자간 — `em` 계수끼리 비교 |
| 요약 줄 | `mt-0.5` | 2 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/ScreenHeader.kt` | `Column(verticalArrangement = Arrangement.spacedBy(TITLE_SUBTITLE_SPACING))` · `private val TITLE_SUBTITLE_SPACING = 2.dp` | 2 | 일치 | 제목 ↔ 요약 줄 간격 |
| 요약 줄 | `text-[12px]` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/ScreenHeader.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `val base = DesignTokens.Typography.style(DesignTokens.Typography.captionSm)` · `val captionSm = 12.sp` | 12 | 일치 | 요약 줄 글자 크기 = `captionSm` |
| 요약 줄 | `text-stone-500` | #78716C | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/ScreenHeader.kt` | `color = ink.copy(alpha = 0.55f),` · `val ink = DesignTokens.Colors.ink(area)` | #1E2A3A/0.55 | 허용 S5 | 요약 줄 색 — 목업 stone-500, 구현 영역 ink 55% |
| 요약 줄 | — | sans | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/ScreenHeader.kt` | `subtitleMonospaced = area == TodoArea.WORK,` · `style = if (subtitleMonospaced) base.copy(fontFamily = FontFamily.Monospace) else base,` | monospace | 불일치 | 목업 요약 줄(「12 OPEN · 8 DONE · DEADLINE 3」)은 `.stamp` 클래스가 없어 본문 산세리프로 그리는데 구현은 회사 영역일 때 요약 줄을 고정폭(`FontFamily.Monospace`)으로 그린다. 구현을 맞추거나 목업을 고쳐야 닫힌다 |
| 추가 버튼 | `w-10` | 40 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `.size(ADD_BUTTON_SIZE)` · `private val ADD_BUTTON_SIZE = 40.dp` | 40 | 일치 | 버튼 너비 |
| 추가 버튼 | `h-10` | 40 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `.size(ADD_BUTTON_SIZE)` · `private val ADD_BUTTON_SIZE = 40.dp` | 40 | 일치 | 버튼 높이 |
| 추가 버튼 | `bg-[var(--slate)]` | #355577 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `.background(DesignTokens.Colors.accent(area.designArea))` | #355577 | 일치 | 버튼 배경 = 영역 accent(모양은 `RoundedCornerShape(area.rowRadius)` — 회사는 0dp 라 각진 사각형) |
| 추가 버튼 | `text-white` | #FFFFFF | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `tint = Color.White,` | #FFFFFF | 일치 | 더하기 글리프 색 = 흰색 |
| 글리프 18 (추가 · 삭제) | `width:18px` | 18 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `modifier = Modifier.size(ADD_ICON_SIZE)` · `private val ADD_ICON_SIZE = 18.dp` | 18 | 일치 | 더하기 글리프 너비 |
| 글리프 18 (추가 · 삭제) | `height:18px` | 18 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `modifier = Modifier.size(ADD_ICON_SIZE)` · `private val ADD_ICON_SIZE = 18.dp` | 18 | 일치 | 더하기 글리프 높이 |
| 글리프 18 (추가 · 삭제) | `width:18px` | 18 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/SwipeToDelete.kt` | `modifier = Modifier.size(TRASH_ICON_SIZE),` · `private val TRASH_ICON_SIZE = 18.dp` | 18 | 일치 | 휴지통 글리프 너비 |
| 글리프 18 (추가 · 삭제) | `height:18px` | 18 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/SwipeToDelete.kt` | `modifier = Modifier.size(TRASH_ICON_SIZE),` · `private val TRASH_ICON_SIZE = 18.dp` | 18 | 일치 | 휴지통 글리프 높이 |
| 검색 필드 | `mt-3` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/ScreenHeader.kt` | `bottomPadding = DesignTokens.Spacing.md,` · `bottomPadding: Dp = DesignTokens.Spacing.sm` · `bottom = bottomPadding` | 12 | 일치 | 제목 줄 ↔ 검색 필드 간격 — 이 화면은 `ScreenHeader` 의 `bottomPadding` 에 `Spacing.md` 를 넘긴다(기본 `Spacing.sm` 8 을 덮는다) |
| 검색 필드 | `gap-2` | 8 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.sm),` | 8 | 일치 | 돋보기 ↔ 입력 간격 = `Spacing.sm` |
| 검색 필드 | `bg-white` | #FFFFFF | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `.background(DesignTokens.Colors.card(tone))` | #FFFFFF | 일치 | 검색 필드 배경 = 영역 card(회사 라이트 흰색) |
| 검색 필드 | `border` | 1 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `.border(BORDER_WIDTH, DesignTokens.Colors.rule(tone), shape)` · `private val BORDER_WIDTH = 1.dp` | 1 | 일치 | 검색 필드 보더 두께 |
| 검색 필드 | `border-[var(--rule)]` | #D6DEE9 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `.border(BORDER_WIDTH, DesignTokens.Colors.rule(tone), shape)` | #D6DEE9 | 일치 | 보더 색 = 영역 rule |
| 검색 필드 | `px-3` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `.padding(horizontal = DesignTokens.Spacing.md, vertical = DesignTokens.Spacing.sm)` | 12 | 일치 | 좌우 안쪽 여백 = `Spacing.md` |
| 검색 필드 | `py-2` | 8 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `.padding(horizontal = DesignTokens.Spacing.md, vertical = DesignTokens.Spacing.sm)` | 8 | 일치 | 상하 안쪽 여백 = `Spacing.sm` |
| 검색 필드 | `rounded-md` | 6 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoAreaStyle.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `val shape = RoundedCornerShape(area.searchRadius)` · `if (this == TodoArea.PERSONAL) DesignTokens.Radius.card else DesignTokens.Radius.key` · `val key = 6.dp` | 6 | 일치 | 검색 필드 라운드 — 회사는 `Radius.key` |
| 검색 돋보기 | `height:14px` | 14 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `modifier = Modifier.size(SEARCH_ICON_SIZE),` · `private val SEARCH_ICON_SIZE = 14.dp` | 14 | 일치 | 돋보기 글리프 높이 |
| 검색 돋보기 | `width:14px` | 14 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `modifier = Modifier.size(SEARCH_ICON_SIZE),` · `private val SEARCH_ICON_SIZE = 14.dp` | 14 | 일치 | 돋보기 글리프 너비 |
| 검색 돋보기 | `text-stone-400` | #A8A29E | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `tint = ink.copy(alpha = 0.45f),` · `val ink = DesignTokens.Colors.ink(tone)` | #1E2A3A/0.45 | 허용 S5 | 돋보기 색 — 목업 stone-400, 구현 영역 ink 45% |
| 검색 자리표시 | `text-[13px]` | 13 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `textStyle = DesignTokens.Typography.style(DesignTokens.Typography.bodySm),` · `val bodySm = 13.sp` | 13 | 일치 | 자리표시·입력 글자 크기 = `bodySm` |
| 검색 자리표시 | `text-stone-400` | #A8A29E | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `placeholderColor = ink.copy(alpha = 0.45f),` · `val ink = DesignTokens.Colors.ink(tone)` | #1E2A3A/0.45 | 허용 S5 | 자리표시 색 — 목업 stone-400, 구현 영역 ink 45% |
| 스크롤 본문 | `px-5` | 20 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `start = DesignTokens.Spacing.xl, end = DesignTokens.Spacing.xl,` · `.padding(horizontal = DesignTokens.Spacing.xl, vertical = DesignTokens.Spacing.sm)` | 20 | 일치 | 본문 좌우 여백 = `Spacing.xl`(섹션 머리·행·오류 줄·안내 줄이 같은 값을 각자 준다) |
| 스크롤 본문 | `pt-2` | 8 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoAreaStyle.kt` | `top = area.listTopInset,` · `TodoArea.WORK -> DesignTokens.Spacing.sm` | 8 | 일치 | 빈 상태·불러오는 중·오류 프레임 — 안내 줄 위 여백 `listTopInset`(회사 `Spacing.sm`) 8. 안내 줄 `py-5` 20 이 더해져 위 28 은 목업(8+20)과 같다 |
| 스크롤 본문 | `pt-2` | 8 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoAreaStyle.kt` | `top = if (isFirstSection) area.listTopInset + DesignTokens.Spacing.xs else DesignTokens.Spacing.md,` · `TodoArea.WORK -> DesignTokens.Spacing.sm` | 8+4 | 불일치 | 목록 프레임 — 본문 위 8 이 첫 섹션 머리 자신의 `pt-1` 4 와 합쳐져 첫 머리 위 실효 12 다. 구현은 첫 머리 위 여백을 `listTopInset + Spacing.xs`(8+4) 한 수식으로 주어 실효 값(12)은 같지만 단일 수식의 값이 아니라 합이다 |
| 스크롤 본문 | `pb-6` | 24 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `bottom = if (isLast) DesignTokens.Spacing.xxl else DesignTokens.Spacing.cardGap / 2,` | 24 | 일치 | 목록 프레임의 본문 아래 여백 = 마지막 행 아래 `Spacing.xxl` |
| 스크롤 본문 | `pb-6` | 24 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `bottom = DesignTokens.Spacing.xxl,` | 24 | 일치 | 빈 상태·불러오는 중·오류 프레임의 본문 아래 여백 = 안내 줄 `Box` 아래 `Spacing.xxl`(안내 줄 `py-5` 20 이 더해져 44 는 목업과 같다) |
| 스크롤 본문 | `space-y-1.5` | 6 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `top = DesignTokens.Spacing.cardGap / 2,` · `bottom = if (isLast) DesignTokens.Spacing.xxl else DesignTokens.Spacing.cardGap / 2,` · `val cardGap = 6.dp` | 6/2+6/2 | 불일치 | 행 사이 간격이 간격 인자가 아니라 행마다 위·아래 `cardGap / 2` 3 씩이라 인접 행 사이 실효 6(3+3) — 값은 목업과 같지만 단일 수식이 아닌 합이다. 섹션 머리 ↔ 행(목업 6+`pb-1.5` 6=12, 구현 머리 아래 6+행 위 3=9)·행 ↔ 다음 머리(목업 6+`pt-3` 12=18, 구현 행 아래 3+머리 위 12=15)는 실효 값도 3 씩 모자란다 |
| 첫 섹션 머리 | `gap-2` | 8 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoAreaStyle.kt` | `horizontalArrangement = Arrangement.spacedBy(area.sectionHeadSpacing),` · `TodoArea.WORK -> DesignTokens.Spacing.sm` | 8 | 일치 | 막대 ↔ 제목 ↔ 구분선 간격 = `sectionHeadSpacing`(회사 `Spacing.sm`) |
| 첫 섹션 머리 | `pt-1` | 4 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoAreaStyle.kt` | `top = if (isFirstSection) area.listTopInset + DesignTokens.Spacing.xs else DesignTokens.Spacing.md,` · `TodoArea.WORK -> DesignTokens.Spacing.sm` | 8+4 | 불일치 | 첫 머리 위 여백 4 는 본문 `pt-2` 8 과 합쳐 실효 12 다(위 `스크롤 본문 pt-2` 행). 구현은 `listTopInset + Spacing.xs`(8+4) 한 수식이라 어느 쪽이 어느 몫인지 나뉘지 않는다 |
| 첫 섹션 머리 | `pb-1.5` | 6 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoAreaStyle.kt` | `bottom = area.sectionHeaderBottom,` · `TodoArea.WORK -> WORK_SECTION_HEADER_BOTTOM` · `private val WORK_SECTION_HEADER_BOTTOM = 6.dp` | 6 | 일치 | 머리 아래 여백 = `sectionHeaderBottom`(회사 6) |
| 이후 섹션 머리 | `gap-2` | 8 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoAreaStyle.kt` | `horizontalArrangement = Arrangement.spacedBy(area.sectionHeadSpacing),` · `TodoArea.WORK -> DesignTokens.Spacing.sm` | 8 | 일치 | 막대 ↔ 제목 ↔ 구분선 간격 = `sectionHeadSpacing`(회사 `Spacing.sm`) |
| 이후 섹션 머리 | `pt-3` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `top = if (isFirstSection) area.listTopInset + DesignTokens.Spacing.xs else DesignTokens.Spacing.md,` | 12 | 일치 | 둘째 이후 머리 위 여백 = `Spacing.md`(앞 행 아래 3 이 더해지는 실효는 `스크롤 본문 space-y-1.5` 행) |
| 이후 섹션 머리 | `pb-1.5` | 6 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoAreaStyle.kt` | `bottom = area.sectionHeaderBottom,` · `TodoArea.WORK -> WORK_SECTION_HEADER_BOTTOM` · `private val WORK_SECTION_HEADER_BOTTOM = 6.dp` | 6 | 일치 | 머리 아래 여백 = `sectionHeaderBottom`(회사 6) |
| 기한 섹션 막대 | `w-1` | 4 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoAreaStyle.kt` | `.width(area.sectionBarWidth)` · `TodoArea.WORK -> DesignTokens.Spacing.xs` | 4 | 일치 | 막대 너비 = `sectionBarWidth`(회사 `Spacing.xs`) — 구현의 열린 섹션 막대 기준 |
| 기한 섹션 막대 | `h-3` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `.height(DesignTokens.Spacing.md)` | 12 | 일치 | 막대 높이 = `Spacing.md` — 구현의 열린 섹션 막대 기준 |
| 기한 섹션 막대 | `bg-[#C2554F]` | #C2554F | — | — | — | 불일치 | 목업 「DUE TODAY」 머리의 붉은 막대(`#C2554F`)는 구현에 대응이 없다 — 구현에 기한별 섹션이 없다 — 열린 항목은 `OPEN · n` 한 섹션(`TodoList` 의 `section(key = "open")`)에 모이고 `DUE TODAY`·`THIS WEEK`·`BACKLOG` 로 나뉘지 않는다. 구현을 맞추거나 목업을 고쳐야 닫힌다 |
| 섹션 제목 | `text-[12px]` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoAreaStyle.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `style = DesignTokens.Typography.style(area.sectionTitleSize, FontWeight.Bold)` · `TodoArea.WORK -> DesignTokens.Typography.captionSm` · `val captionSm = 12.sp` | 12 | 일치 | 섹션 제목 글자 크기 = `sectionTitleSize`(회사 `captionSm`) |
| 섹션 제목 | `font-bold` | bold | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `style = DesignTokens.Typography.style(area.sectionTitleSize, FontWeight.Bold)` | bold | 일치 | 섹션 제목 굵기 |
| 섹션 제목 | `font-family:'SF Mono','Menlo',monospace` | monospace | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `style = DesignTokens.Typography.style(area.sectionTitleSize, FontWeight.Bold)` · `family: Family = Family.Sans,` | sans | 불일치 | 목업 `.stamp` 는 섹션 제목을 고정폭 서체로 그리는데 구현은 `Typography.style` 기본 산세리프다(`SectionHeader` 가 서체를 덮지 않는다). 구현을 `FontFamily.Monospace` 로 맞추거나 목업을 고쳐야 닫힌다 |
| 섹션 제목 | `tracking-wide` | 0.025em | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoAreaStyle.kt` | `.copy(letterSpacing = area.sectionTitleTracking)` · `TodoArea.WORK -> WORK_SECTION_TITLE_TRACKING` · `private val WORK_SECTION_TITLE_TRACKING = 0.3.sp` | 0.3 | 일치 | 자간 — `tracking-wide` 0.025em × 12 = 0.3(같은 요소의 `.stamp` 자간 선언은 이 유틸리티가 덮는다) |
| 섹션 제목 | `uppercase` | uppercase | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `if (area.sectionTitleUppercase) label.uppercase() else label,` | uppercase | 일치 | 대문자 변환 — 회사 영역만(`sectionTitleUppercase`) |
| 백로그 섹션 제목 | `text-[12px]` | 12 | — | — | — | 불일치 | 구현에 백로그 섹션이 없다 — 구현에 기한별 섹션이 없다 — 열린 항목은 `OPEN · n` 한 섹션(`TodoList` 의 `section(key = "open")`)에 모이고 `DUE TODAY`·`THIS WEEK`·`BACKLOG` 로 나뉘지 않는다. |
| 백로그 섹션 제목 | `font-bold` | bold | — | — | — | 불일치 | 구현에 백로그 섹션이 없다 — 구현에 기한별 섹션이 없다 — 열린 항목은 `OPEN · n` 한 섹션(`TodoList` 의 `section(key = "open")`)에 모이고 `DUE TODAY`·`THIS WEEK`·`BACKLOG` 로 나뉘지 않는다. |
| 백로그 섹션 제목 | `font-family:'SF Mono','Menlo',monospace` | monospace | — | — | — | 불일치 | 구현에 백로그 섹션이 없다 — 구현에 기한별 섹션이 없다 — 열린 항목은 `OPEN · n` 한 섹션(`TodoList` 의 `section(key = "open")`)에 모이고 `DUE TODAY`·`THIS WEEK`·`BACKLOG` 로 나뉘지 않는다. |
| 백로그 섹션 제목 | `tracking-wide` | 0.025em | — | — | — | 불일치 | 구현에 백로그 섹션이 없다 — 구현에 기한별 섹션이 없다 — 열린 항목은 `OPEN · n` 한 섹션(`TodoList` 의 `section(key = "open")`)에 모이고 `DUE TODAY`·`THIS WEEK`·`BACKLOG` 로 나뉘지 않는다. |
| 백로그 섹션 제목 | `uppercase` | uppercase | — | — | — | 불일치 | 구현에 백로그 섹션이 없다 — 구현에 기한별 섹션이 없다 — 열린 항목은 `OPEN · n` 한 섹션(`TodoList` 의 `section(key = "open")`)에 모이고 `DUE TODAY`·`THIS WEEK`·`BACKLOG` 로 나뉘지 않는다. |
| 백로그 섹션 제목 | `text-stone-500` | #78716C | — | — | — | 불일치 | 구현에 백로그 섹션이 없다(백로그 행도 열린 섹션 머리 아래에 그린다) — 색이 아니라 섹션 구성의 차이다 |
| 완료 섹션 제목 | `text-[12px]` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoAreaStyle.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `style = DesignTokens.Typography.style(area.sectionTitleSize, FontWeight.Bold)` · `TodoArea.WORK -> DesignTokens.Typography.captionSm` · `val captionSm = 12.sp` | 12 | 일치 | 섹션 제목 글자 크기 = `sectionTitleSize`(회사 `captionSm`) |
| 완료 섹션 제목 | `font-bold` | bold | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `style = DesignTokens.Typography.style(area.sectionTitleSize, FontWeight.Bold)` | bold | 일치 | 섹션 제목 굵기 |
| 완료 섹션 제목 | `font-family:'SF Mono','Menlo',monospace` | monospace | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `style = DesignTokens.Typography.style(area.sectionTitleSize, FontWeight.Bold)` · `family: Family = Family.Sans,` | sans | 불일치 | 목업 `.stamp` 는 섹션 제목을 고정폭 서체로 그리는데 구현은 `Typography.style` 기본 산세리프다(`SectionHeader` 가 서체를 덮지 않는다). 구현을 `FontFamily.Monospace` 로 맞추거나 목업을 고쳐야 닫힌다 |
| 완료 섹션 제목 | `tracking-wide` | 0.025em | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoAreaStyle.kt` | `.copy(letterSpacing = area.sectionTitleTracking)` · `TodoArea.WORK -> WORK_SECTION_TITLE_TRACKING` · `private val WORK_SECTION_TITLE_TRACKING = 0.3.sp` | 0.3 | 일치 | 자간 — `tracking-wide` 0.025em × 12 = 0.3(같은 요소의 `.stamp` 자간 선언은 이 유틸리티가 덮는다) |
| 완료 섹션 제목 | `uppercase` | uppercase | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `if (area.sectionTitleUppercase) label.uppercase() else label,` | uppercase | 일치 | 대문자 변환 — 회사 영역만(`sectionTitleUppercase`) |
| 완료 섹션 제목 | `text-stone-400` | #A8A29E | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `titleOpacity = DONE_TITLE_OPACITY,` · `color = ink.copy(alpha = titleOpacity),` · `private const val DONE_TITLE_OPACITY = 0.45f` · `val ink = DesignTokens.Colors.ink(tone)` | #1E2A3A/0.45 | 허용 S5 | 완료 섹션 제목 색 — 목업 stone-400, 구현 영역 ink 45% |
| 섹션 구분선 | `h-px` | 1 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `Box(Modifier.weight(1f).height(SECTION_RULE_HEIGHT).background(DesignTokens.Colors.rule(tone)))` · `private val SECTION_RULE_HEIGHT = 1.dp` | 1 | 일치 | 구분선 두께 — 남는 폭을 채우는 1dp `Box`(회사만 `showsSectionRule`) |
| 섹션 구분선 | `bg-[var(--rule)]` | #D6DEE9 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `Box(Modifier.weight(1f).height(SECTION_RULE_HEIGHT).background(DesignTokens.Colors.rule(tone)))` | #D6DEE9 | 일치 | 구분선 색 = 영역 rule |
| 급한 행 카드 | `bg-white` | #FFFFFF | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `.background(DesignTokens.Colors.card(tone).copy(alpha = if (item.isDone) 0.5f else 1f))` | #FFFFFF | 일치 | 행 배경 = 영역 card(미완료 행은 불투명도 1) |
| 급한 행 카드 | `border-[var(--rule)]` | #D6DEE9 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `.border(BORDER_WIDTH, DesignTokens.Colors.rule(tone), shape)` | #D6DEE9 | 일치 | 보더 색 = 영역 rule |
| 급한 행 카드 | `border-l-[3px]` | left 3 | — | — | — | 불일치 | 목업 마감 임박 행은 왼쪽 보더만 3 로 굵게 그리는데 구현 `TodoRow` 는 모든 행에 같은 1dp 보더(`.border(BORDER_WIDTH, …, shape)`)뿐이다 — 급한 행 강조가 구현에 없다. 구현을 맞추거나 목업을 고쳐야 닫힌다 |
| 급한 행 카드 | `border-l-[#C2554F]` | left #C2554F | — | — | — | 불일치 | 왼쪽 보더의 붉은 색(`#C2554F`)도 구현에 없다(위 `border-l-[3px]` 행과 같은 사유) |
| 급한 행 카드 | `border-y` | y 1 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `.border(BORDER_WIDTH, DesignTokens.Colors.rule(tone), shape)` · `private val BORDER_WIDTH = 1.dp` | y 1 | 일치 | 위·아래 보더 두께 1 = `BORDER_WIDTH` |
| 급한 행 카드 | `border-r` | right 1 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `.border(BORDER_WIDTH, DesignTokens.Colors.rule(tone), shape)` · `private val BORDER_WIDTH = 1.dp` | right 1 | 일치 | 오른쪽 보더 두께 1 = `BORDER_WIDTH` |
| 급한 행 카드 | `p-3.5` | 14 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `.padding(ROW_PADDING),` · `private val ROW_PADDING = 14.dp` | 14 | 일치 | 행 안쪽 여백 |
| 급한 행 카드 | `gap-3` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.md),` | 12 | 일치 | 체크 ↔ 본문 간격 = `Spacing.md` |
| 체크 | `h-5` | 20 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoRowParts.kt` · `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoAreaStyle.kt` | `.size(area.checkSize)` · `TodoArea.WORK -> WORK_CHECK_SIZE` · `private val WORK_CHECK_SIZE = 20.dp` | 20 | 일치 | 체크 높이 = `checkSize`(회사 20) |
| 체크 | `mt-0.5` | 2 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `.padding(top = ROW_CHECK_TOP)` · `private val ROW_CHECK_TOP = 2.dp` | 2 | 일치 | 체크 위 여백 |
| 체크 | `w-5` | 20 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoRowParts.kt` · `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoAreaStyle.kt` | `.size(area.checkSize)` · `TodoArea.WORK -> WORK_CHECK_SIZE` · `private val WORK_CHECK_SIZE = 20.dp` | 20 | 일치 | 체크 너비 |
| 체크 | `border:1.6px solid var(--slate)` | 1.6 #355577 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoRowParts.kt` | `.border(CHECK_STROKE, accent, shape)` · `private val CHECK_STROKE = 1.6.dp` · `val accent = DesignTokens.Colors.accent(area.designArea)` | 1.6 #355577 | 일치 | 체크 테두리 — 두께 1.6 · 색 영역 accent(모양은 회사 `RectangleShape`) |
| 체크 | `background:transparent` | transparent | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoRowParts.kt` | `.background(if (isDone) accent else Color.Transparent)` | transparent | 일치 | 미완료 체크 배경 = 투명 |
| 급한 행 제목 | `text-[15px]` | 15 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `style = DesignTokens.Typography.style(DesignTokens.Typography.bodyLg, area.rowTitleWeight).copy(` · `val bodyLg = 15.sp` | 15 | 일치 | 행 제목 글자 크기 = `bodyLg` |
| 급한 행 제목 | `leading-snug` | 1.375 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `lineHeight = ROW_TITLE_LINE_HEIGHT,` · `private val ROW_TITLE_LINE_HEIGHT = 1.375.em` | 1.375 | 일치 | 행 제목 줄 높이 = 글자 크기의 1.375배 |
| 급한 행 제목 | `font-medium` | medium | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoAreaStyle.kt` | `DesignTokens.Typography.style(DesignTokens.Typography.bodyLg, area.rowTitleWeight)` · `TodoArea.WORK -> FontWeight.Medium` | medium | 일치 | 행 제목 굵기 = `rowTitleWeight`(회사 Medium) |
| 메타 줄 | `font-family:'SF Mono','Menlo',monospace` | monospace | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoRowMeta.kt` | `val style: TextStyle = if (area == TodoArea.WORK) base.copy(fontFamily = FontFamily.Monospace) else base` | monospace | 일치 | 회사 메타 줄은 고정폭(`FontFamily.Monospace`) |
| 메타 줄 | `gap-3` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoRowMeta.kt` | `horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.md),` | 12 | 일치 | 메타 조각 사이 간격 = `Spacing.md`(구분점 `·` 이 조각 사이에 끼므로 점 앞뒤 12 씩) |
| 메타 줄 | `letter-spacing:.04em` | 0.04em | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoRowMeta.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `val base = DesignTokens.Typography.style(DesignTokens.Typography.captionXs)` · `letterSpacing = (-0.01).em` | -0.01em | 불일치 | 목업 `.stamp` 자간 +0.04em, 구현은 `Typography.style` 기본 −0.01em 을 그대로 쓴다(`letterSpacing` 을 덮지 않는다) |
| 메타 줄 | `mt-1.5` | 6 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(ROW_TEXT_SPACING))` · `private val ROW_TEXT_SPACING = 6.dp` | 6 | 일치 | 제목 ↔ 메타 줄 간격 |
| 메타 줄 | `text-[11px]` | 11 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoRowMeta.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `val base = DesignTokens.Typography.style(DesignTokens.Typography.captionXs)` · `val captionXs = 11.sp` | 11 | 일치 | 메타 글자 크기 = `captionXs` |
| 메타 줄 | `text-stone-500` | #78716C | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoRowMeta.kt` | `val color = DesignTokens.Colors.ink(area.designArea).copy(alpha = 0.55f)` | #1E2A3A/0.55 | 허용 S5 | 메타 줄 색 — 목업 stone-500, 구현 영역 ink 55% |
| 메타 줄 | `uppercase` | uppercase | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoRowMeta.kt` | `val text = if (area == TodoArea.WORK) part.uppercase() else part` | uppercase | 일치 | 대문자 변환 — 회사 영역만 |
| 메타 구분점 | `text-stone-300` | #D6D3D1 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoRowMeta.kt` | `Text("·", style = style, color = color)` · `val color = DesignTokens.Colors.ink(area.designArea).copy(alpha = 0.55f)` | #1E2A3A/0.55 | 불일치 | 구분점 색 — 목업 stone-300 `#D6D3D1`(흐린 점), 구현은 메타 글자와 같은 영역 ink 55%. `_deviations.md` S5 는 이 자리를 대상이 아니라고 명시한다(다크 목업도 stone) — 구현을 맞추거나 목업을 영역 ink 투명도로 바꿔야 닫힌다 |
| 열린 섹션 막대 | `w-1` | 4 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoAreaStyle.kt` | `.width(area.sectionBarWidth)` · `TodoArea.WORK -> DesignTokens.Spacing.xs` | 4 | 일치 | 막대 너비 = `sectionBarWidth` |
| 열린 섹션 막대 | `h-3` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `.height(DesignTokens.Spacing.md)` | 12 | 일치 | 막대 높이 = `Spacing.md` |
| 열린 섹션 막대 | `bg-[var(--slate)]` | #355577 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `.background(if (titleOpacity == 1f) DesignTokens.Colors.accent(tone) else ink.copy(alpha = titleOpacity)),` | #355577 | 일치 | 열린 섹션 막대 색 = 영역 accent(`titleOpacity == 1f`) |
| 행 카드 | `bg-white` | #FFFFFF | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `.background(DesignTokens.Colors.card(tone).copy(alpha = if (item.isDone) 0.5f else 1f))` | #FFFFFF | 일치 | 행 배경 = 영역 card(미완료 행은 불투명도 1) |
| 행 카드 | `border` | 1 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `.border(BORDER_WIDTH, DesignTokens.Colors.rule(tone), shape)` · `private val BORDER_WIDTH = 1.dp` | 1 | 일치 | 행 보더 두께 = `BORDER_WIDTH` |
| 행 카드 | `border-[var(--rule)]` | #D6DEE9 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `.border(BORDER_WIDTH, DesignTokens.Colors.rule(tone), shape)` | #D6DEE9 | 일치 | 보더 색 = 영역 rule |
| 행 카드 | `p-3.5` | 14 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `.padding(ROW_PADDING),` · `private val ROW_PADDING = 14.dp` | 14 | 일치 | 행 안쪽 여백 |
| 행 카드 | `gap-3` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.md),` | 12 | 일치 | 체크 ↔ 본문 간격 = `Spacing.md` |
| 행 제목 | `text-[15px]` | 15 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `style = DesignTokens.Typography.style(DesignTokens.Typography.bodyLg, area.rowTitleWeight).copy(` · `val bodyLg = 15.sp` | 15 | 일치 | 행 제목 글자 크기 = `bodyLg` |
| 행 제목 | `leading-snug` | 1.375 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `lineHeight = ROW_TITLE_LINE_HEIGHT,` · `private val ROW_TITLE_LINE_HEIGHT = 1.375.em` | 1.375 | 일치 | 행 제목 줄 높이 = 글자 크기의 1.375배 |
| 행 제목 | — | regular | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoAreaStyle.kt` | `DesignTokens.Typography.style(DesignTokens.Typography.bodyLg, area.rowTitleWeight)` · `TodoArea.WORK -> FontWeight.Medium` | medium | 불일치 | 목업은 마감 임박 행의 제목만 `font-medium` 이고 나머지 행(완료 행 포함)은 기본 굵기 400 인데, 구현은 회사의 모든 행 제목을 Medium(`rowTitleWeight`)으로 그린다. 구현을 맞추거나 목업을 고쳐야 닫힌다 |
| 흐린 섹션 막대 | `w-1` | 4 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoAreaStyle.kt` | `.width(area.sectionBarWidth)` · `TodoArea.WORK -> DesignTokens.Spacing.xs` | 4 | 일치 | 막대 너비 — 구현의 완료 섹션 막대 기준(백로그 막대는 구현에 없다) |
| 흐린 섹션 막대 | `h-3` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `.height(DesignTokens.Spacing.md)` | 12 | 일치 | 막대 높이 |
| 흐린 섹션 막대 | `bg-stone-400` | #A8A29E | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `.background(if (titleOpacity == 1f) DesignTokens.Colors.accent(tone) else ink.copy(alpha = titleOpacity)),` · `titleOpacity = DONE_TITLE_OPACITY,` · `private const val DONE_TITLE_OPACITY = 0.45f` · `val ink = DesignTokens.Colors.ink(tone)` | #1E2A3A/0.45 | 불일치 | 완료 섹션 막대 색 — 목업 stone-400 `#A8A29E`, 구현 영역 ink 45%. `_deviations.md` S5 는 섹션 막대를 대상에 넣지 않는다(제목 글자만 대상) — 구현을 맞추거나 허용목록에 더해야 닫힌다 |
| 삭제 패널 | `w-[74px]` | 74 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/SwipeToDelete.kt` | `Modifier.width(ACTION_WIDTH).fillMaxHeight(),` · `private val ACTION_WIDTH = 74.dp` | 74 | 일치 | 삭제 패널 너비 |
| 삭제 패널 | `bg-[#9C3F2D]` | #9C3F2D | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/SwipeToDelete.kt` | `Modifier.fillMaxSize().background(DesignTokens.Colors.destructive(area)),` | #9C3F2D | 일치 | 패널 채움 = 영역 destructive(회사 라이트 `#9C3F2D`) |
| 삭제 패널 | `gap-1` | 4 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/SwipeToDelete.kt` | `Arrangement.spacedBy(DesignTokens.Spacing.xs, Alignment.CenterVertically)` | 4 | 일치 | 글리프 ↔ 라벨 간격 |
| 삭제 패널 | `text-white` | #FFFFFF | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/SwipeToDelete.kt` | `tint = Color.White,` · `color = Color.White,` | #FFFFFF | 일치 | 글리프·라벨 색 = 흰색 |
| 삭제 라벨 | `text-[12px]` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/SwipeToDelete.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `DesignTokens.Typography.style(DesignTokens.Typography.captionSm, FontWeight.SemiBold)` · `val captionSm = 12.sp` | 12 | 일치 | 삭제 라벨 크기 = `captionSm` |
| 삭제 라벨 | `font-semibold` | semibold | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/SwipeToDelete.kt` | `DesignTokens.Typography.style(DesignTokens.Typography.captionSm, FontWeight.SemiBold)` | semibold | 일치 | 삭제 라벨 굵기 |
| 스와이프된 카드 | `bg-white` | #FFFFFF | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `.background(DesignTokens.Colors.card(tone).copy(alpha = if (item.isDone) 0.5f else 1f))` | #FFFFFF | 일치 | 행 배경 = 영역 card(미완료 행은 불투명도 1) |
| 스와이프된 카드 | `border` | 1 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `.border(BORDER_WIDTH, DesignTokens.Colors.rule(tone), shape)` · `private val BORDER_WIDTH = 1.dp` | 1 | 일치 | 행 보더 두께 = `BORDER_WIDTH` |
| 스와이프된 카드 | `border-[var(--rule)]` | #D6DEE9 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `.border(BORDER_WIDTH, DesignTokens.Colors.rule(tone), shape)` | #D6DEE9 | 일치 | 보더 색 = 영역 rule |
| 스와이프된 카드 | `p-3.5` | 14 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `.padding(ROW_PADDING),` · `private val ROW_PADDING = 14.dp` | 14 | 일치 | 행 안쪽 여백 |
| 스와이프된 카드 | `gap-3` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.md),` | 12 | 일치 | 체크 ↔ 본문 간격 = `Spacing.md` |
| 완료 카드 | `bg-white/50` | #FFFFFF/0.5 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `.background(DesignTokens.Colors.card(tone).copy(alpha = if (item.isDone) 0.5f else 1f))` | #FFFFFF/0.5 | 일치 | 완료 행 배경 = 영역 card 50% |
| 완료 카드 | `border` | 1 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `.border(BORDER_WIDTH, DesignTokens.Colors.rule(tone), shape)` · `private val BORDER_WIDTH = 1.dp` | 1 | 일치 | 행 보더 두께 = `BORDER_WIDTH` |
| 완료 카드 | `border-[var(--rule)]` | #D6DEE9 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `.border(BORDER_WIDTH, DesignTokens.Colors.rule(tone), shape)` | #D6DEE9 | 일치 | 보더 색 = 영역 rule |
| 완료 카드 | `gap-3` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `horizontalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.md),` | 12 | 일치 | 체크 ↔ 본문 간격 = `Spacing.md` |
| 완료 카드 | `opacity-60` | 0.6 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `.alpha(if (item.isDone) 0.6f else 1f)` | 0.6 | 일치 | 완료 행 전체 불투명도 0.6 |
| 완료 카드 | `p-3.5` | 14 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `.padding(ROW_PADDING),` · `private val ROW_PADDING = 14.dp` | 14 | 일치 | 행 안쪽 여백 |
| 완료 체크 | `h-5` | 20 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoRowParts.kt` · `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoAreaStyle.kt` | `.size(area.checkSize)` · `TodoArea.WORK -> WORK_CHECK_SIZE` · `private val WORK_CHECK_SIZE = 20.dp` | 20 | 일치 | 체크 높이 = `checkSize`(회사 20) |
| 완료 체크 | `mt-0.5` | 2 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `.padding(top = ROW_CHECK_TOP)` · `private val ROW_CHECK_TOP = 2.dp` | 2 | 일치 | 체크 위 여백 |
| 완료 체크 | `w-5` | 20 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoRowParts.kt` · `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoAreaStyle.kt` | `.size(area.checkSize)` · `TodoArea.WORK -> WORK_CHECK_SIZE` · `private val WORK_CHECK_SIZE = 20.dp` | 20 | 일치 | 체크 너비 |
| 완료 체크 | `border:1.6px solid var(--slate)` | 1.6 #355577 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoRowParts.kt` | `.border(CHECK_STROKE, accent, shape)` · `private val CHECK_STROKE = 1.6.dp` · `val accent = DesignTokens.Colors.accent(area.designArea)` | 1.6 #355577 | 일치 | 체크 테두리 — 두께 1.6 · 색 영역 accent(모양은 회사 `RectangleShape`) |
| 완료 체크 | `background:var(--slate)` | #355577 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoRowParts.kt` | `.background(if (isDone) accent else Color.Transparent)` · `val accent = DesignTokens.Colors.accent(area.designArea)` | #355577 | 일치 | 완료 체크 채움 = 영역 accent(같은 요소의 `.check` 투명 배경 선언은 `.check.done` 이 덮는다) |
| 체크마크 글리프 | `height:12px` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoRowParts.kt` | `modifier = Modifier.size(CHECKMARK_SIZE),` · `private val CHECKMARK_SIZE = 12.dp` | 12 | 일치 | 체크 표시 글리프 높이 |
| 체크마크 글리프 | `width:12px` | 12 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoRowParts.kt` | `modifier = Modifier.size(CHECKMARK_SIZE),` · `private val CHECKMARK_SIZE = 12.dp` | 12 | 일치 | 체크 표시 글리프 너비 |
| 완료 행 제목 | `text-[15px]` | 15 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `style = DesignTokens.Typography.style(DesignTokens.Typography.bodyLg, area.rowTitleWeight).copy(` · `val bodyLg = 15.sp` | 15 | 일치 | 행 제목 글자 크기 = `bodyLg` |
| 완료 행 제목 | `leading-snug` | 1.375 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `lineHeight = ROW_TITLE_LINE_HEIGHT,` · `private val ROW_TITLE_LINE_HEIGHT = 1.375.em` | 1.375 | 일치 | 행 제목 줄 높이 = 글자 크기의 1.375배 |
| 분리 안내 상자 | `border` | 1 | — | — | — | 허용 S8 | 구현에 이 상자가 없다(`_deviations.md` S8 — 분리 안내 상자는 목업의 설계 주석이라 앱이 그리지 않는다). |
| 분리 안내 상자 | `border-[var(--slate)]/40` | #355577/0.4 | — | — | — | 허용 S8 | 구현에 이 상자가 없다(`_deviations.md` S8 — 분리 안내 상자는 목업의 설계 주석이라 앱이 그리지 않는다). |
| 분리 안내 상자 | `border-dashed` | dashed | — | — | — | 허용 S8 | 구현에 이 상자가 없다(`_deviations.md` S8 — 분리 안내 상자는 목업의 설계 주석이라 앱이 그리지 않는다). |
| 분리 안내 상자 | `leading-relaxed` | 1.625 | — | — | — | 허용 S8 | 구현에 이 상자가 없다(`_deviations.md` S8 — 분리 안내 상자는 목업의 설계 주석이라 앱이 그리지 않는다). |
| 분리 안내 상자 | `mt-4` | 16 | — | — | — | 허용 S8 | 구현에 이 상자가 없다(`_deviations.md` S8 — 분리 안내 상자는 목업의 설계 주석이라 앱이 그리지 않는다). |
| 분리 안내 상자 | `p-3` | 12 | — | — | — | 허용 S8 | 구현에 이 상자가 없다(`_deviations.md` S8 — 분리 안내 상자는 목업의 설계 주석이라 앱이 그리지 않는다). |
| 분리 안내 상자 | `rounded-md` | 6 | — | — | — | 허용 S8 | 구현에 이 상자가 없다(`_deviations.md` S8 — 분리 안내 상자는 목업의 설계 주석이라 앱이 그리지 않는다). |
| 분리 안내 상자 | `text-[11.5px]` | 11.5 | — | — | — | 허용 S8 | 구현에 이 상자가 없다(`_deviations.md` S8 — 분리 안내 상자는 목업의 설계 주석이라 앱이 그리지 않는다). |
| 분리 안내 상자 | `text-stone-500` | #78716C | — | — | — | 허용 S8 | 구현에 이 상자가 없다(`_deviations.md` S8 — 분리 안내 상자는 목업의 설계 주석이라 앱이 그리지 않는다). |
| 분리 안내 머리 | `font-bold` | bold | — | — | — | 허용 S8 | 구현에 이 상자가 없다(`_deviations.md` S8 — 분리 안내 상자는 목업의 설계 주석이라 앱이 그리지 않는다). |
| 분리 안내 머리 | `font-family:'SF Mono','Menlo',monospace` | monospace | — | — | — | 불일치 | 구현에 이 상자가 없다. 다만 `_deviations.md` S8 의 대상 목록은 머리 「N.B.」의 `font-bold`·`text-[var(--slate)]` 두 자리뿐이라 `.stamp` 서체·자간 선언은 열거 밖이다 — 허용 S8 의 대상 목록을 늘리거나 상자를 구현해야 닫힌다 |
| 분리 안내 머리 | `letter-spacing:.04em` | 0.04em | — | — | — | 불일치 | 위 `font-family` 행과 같은 사유 — `.stamp` 자간 선언이 S8 의 대상 목록 밖이다 |
| 분리 안내 머리 | `text-[var(--slate)]` | #355577 | — | — | — | 허용 S8 | 구현에 이 상자가 없다(`_deviations.md` S8 — 분리 안내 상자는 목업의 설계 주석이라 앱이 그리지 않는다). |
| 빈 상태 안내 | `py-5` | 20 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `.padding(vertical = DesignTokens.Spacing.xl)` | 20 | 일치 | 안내 줄 상하 여백 = `Spacing.xl` |
| 빈 상태 안내 | `text-[14px]` | 14 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `DesignTokens.Typography.style(DesignTokens.Typography.body)` · `val body = 14.sp` | 14 | 일치 | 안내 글자 크기 = `body` |
| 빈 상태 안내 | `text-stone-500` | #78716C | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `color = ink.copy(alpha = 0.55f),` · `val ink = DesignTokens.Colors.ink(tone)` | #1E2A3A/0.55 | 허용 S5 | 안내 색 — 목업 stone-500, 구현 영역 ink 55% |
| 빈 상태 안내 | `leading-relaxed` | 1.625 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `.copy(lineHeight = EMPTY_LINE_HEIGHT)` · `private val EMPTY_LINE_HEIGHT = 1.625.em` | 1.625 | 일치 | 안내 줄 높이 = 글자 크기의 1.625배 |
| 로딩 안쪽 | `py-5` | 20 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `.padding(vertical = DesignTokens.Spacing.xl)` | 20 | 일치 | 진행 표시 상하 여백 — 안내 줄과 같은 `Box`(`Alignment.Center`) |
| 오류 줄 | `text-[11px]` | 11 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt` | `style = DesignTokens.Typography.style(DesignTokens.Typography.captionXs),` · `val captionXs = 11.sp` | 11 | 일치 | 오류 글자 크기 = `captionXs` |
| 오류 줄 | `text-[#9C3F2D]` | #9C3F2D | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `color = DesignTokens.Colors.destructive(tone),` | #9C3F2D | 일치 | 오류 글자 색 = 영역 destructive |
| 오류 줄 | — | 0 | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `.padding(horizontal = DesignTokens.Spacing.xl, vertical = DesignTokens.Spacing.sm)` | 8 | 불일치 | 구현은 오류 줄 위·아래에 `Spacing.sm` 8 을 두는데 목업 오류 줄에는 여백 클래스가 없고 앞뒤 간격은 본문 `space-y-1.5` 6 뿐이다 — 오류 줄 ↔ 안내 줄 실효 간격이 구현 8+(안내 줄 위 `listTopInset` 8)+`py-5` 20=36, 목업 6+20=26. 구현을 맞추거나 목업을 고쳐야 닫힌다 |

## 표 S — 요소 순서·유무 (`screen-todo-work`) · 15행

행 순서가 목업 화면의 위 → 아래 순서다(목록 프레임 → 빈 상태 → 불러오는 중 → 오류, 마지막은 구현만 그리는 자리).

| # | 목업 요소 | 목업 인용 | 구현 파일 | 구현 인용 | 판정 | 근거 |
|---|---|---|---|---|---|---|
| 1 | 영역 띠(헤더 위 3 높이 막대) | `<!-- top slate strip` | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `Box(Modifier.fillMaxWidth().height(AREA_STRIP_HEIGHT)` | 일치 | `Column` 의 첫 자식 — 헤더 위, 화면 맨 위 |
| 2 | 헤더(영역 점 → 라벨, 제목, 요약 줄; 우측 끝 추가 버튼) | `<!-- header` | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `ScreenHeader( area = tone,` | 일치 | `ScreenHeader` 가 왼쪽에 영역 라벨 줄(점 → 라벨) 위 · 제목 · 요약 줄 아래, `trailing` 이 오른쪽 끝(`Spacer(weight 1f)` 뒤)에 놓는다 |
| 3 | 추가 버튼 | `<path d="M12 5v14M5 12h14"/>` | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `trailing = { AddButton(area = area,` | 일치 | 헤더 오른쪽 끝의 사각 버튼(더하기 글리프) — 누르면 편집 시트(`TodoEditSheet.kt` — 목업 없음) |
| 4 | 검색 필드(돋보기 → 자리표시) | `<!-- search -->` | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `SearchField(area = area, query = state.query,` | 일치 | 헤더 바로 아래(제목 줄 다음, 목록 위). 목업은 검색 필드가 헤더 상자 안쪽 맨 아래다 |
| 5 | 기한별 섹션(DUE TODAY → THIS WEEK → BACKLOG) | `<!-- urgent group -->` | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `title = if (area == TodoArea.WORK) "OPEN" else "할 일",` | 불일치 | 목업은 열린 항목을 기한별 세 섹션(오늘 마감 · 이번 주 · 백로그)으로 나누고 섹션 머리에 막대 색을 달리 주지만, 구현은 열린 항목을 `OPEN · n` 한 섹션으로 모은다 — 기한 분류 로직이 없다. 구현을 맞추거나 목업을 고쳐야 닫힌다 |
| 6 | 급한 행 강조(왼쪽 3 붉은 보더) | `border-l-[3px] border-l-[#C2554F]` | — | — | 불일치 | 목업은 마감 임박 행의 왼쪽 보더를 붉고 굵게 그리고 제목을 Medium 으로 두지만 구현 `TodoRow` 에는 마감 임박 구분이 없다(모든 행이 같은 보더·Medium 제목) |
| 7 | 행(체크 → 제목 → 메타 줄) | `<button class="check w-5 h-5 grid place-items-center mt-0.5 shrink-0"></button>` | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `TodoCheckBox( area = area,` | 일치 | `TodoRow` 가 체크를 왼쪽에, 오른쪽 `Column` 에 제목 → 메타 줄(`TodoRowMeta`)을 놓는다. 메타 줄은 마감일 → 우선순위 → 메모 순(목업 「오늘 17:00 · P1」「금요일 · 메모: 임시공간」)이고 조각이 없으면 줄 자체를 그리지 않는다 |
| 8 | 스와이프된 행(삭제 패널) | `<!-- 스와이프된 행` | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `SwipeToDelete( area = area.designArea,` | 일치 | 행을 왼쪽으로 밀면 오른쪽에 destructive 패널(휴지통 → 「삭제」)이 드러난다(`dismissDirection == EndToStart` 일 때만 그린다) |
| 9 | 완료 섹션(DONE · n) | `<!-- done` | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `title = if (area == TodoArea.WORK) "DONE" else "완료",` | 일치 | 열린 섹션 다음에 `DONE · n` 섹션 — 회사는 접기 버튼이 없다(`collapsible = area == TodoArea.PERSONAL`). 항목이 없으면 섹션 자체를 그리지 않는다 |
| 10 | 완료 행(흐린 카드·취소선·채운 체크) | `line-through decoration-stone-400` | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `textDecoration = if (item.isDone) TextDecoration.LineThrough else null,` | 일치 | 완료 행은 불투명도 0.6 · 카드 50% · 제목 취소선 · 채운 체크(`TodoCheckBox(isDone)`) |
| 11 | 분리 안내 상자(N.B.) | `separation guard rail` | — | — | 허용 S8 | 구현에 이 상자가 없다 — 목업의 설계 주석이라 앱이 그리지 않는다(`_deviations.md` S8) |
| 12 | 빈 상태 안내 | `아직 할 일이 없습니다. 우상단 + 버튼으로 추가하세요.</p>` | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `if (state.items.isEmpty()) {` | 일치 | 항목이 없으면 섹션·행 대신 안내 한 줄(`else` 가지가 섹션을 그린다). 검색 필드는 그대로 남는다 |
| 13 | 불러오는 중 진행 표시 | `<span class="spinner animate-spin"></span>` | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `CircularProgressIndicator(color = DesignTokens.Colors.accent(tone))` | 일치 | 첫 불러오기 동안 안내 줄 자리에 진행 표시 하나(가운데 정렬) — 크기·두께는 시스템이 정하며 목업 주석도 「시스템이 정한다」고 적는다(`.spinner` 의 20×20 은 측정 대상이 아니다) |
| 14 | 오류 줄 | `<!-- 오류 줄` | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `state.errorMessage?.let { message ->` | 일치 | 목록 맨 위(섹션·안내 줄 앞)에 오류 한 줄 — 오류 문자열이 있을 때만 |
| 15 | 당겨서 새로고침 | — | `android/app/src/main/java/com/dlddu/pocketaide/todos/TodoListScreen.kt` | `PullToRefreshBox(` | 목업 대기 | 목록을 아래로 당겨 새로고침하는 표시(`PullToRefreshBox`)는 구현만 그리고 목업 어느 프레임에도 없다 |

## 표 E — 요소 (`screen-device-name`) · 17행

| 요소 | 목업 선택 인용 |
|---|---|
| Backdrop | `absolute inset-0 bg-[#221F33]/45 z-20` |
| Sheet | `absolute bottom-0 inset-x-0 bg-[var(--sheet)] text-[var(--sheet-ink)] z-40` |
| Handle 여백 | `pt-2.5 pb-1.5 flex justify-center` |
| Handle 막대 | `style=width:36px;height:4px;border-radius:9999px;background:var(--sheet-rule)` |
| Sheet 본문 | `px-6 flex flex-col gap-4` |
| SheetHeader | `pt-2` |
| 제목 | `text-[18px] font-bold tracking-tight` |
| 설명 | `text-[13px] mt-1 text-[var(--sheet-ink)]/60 leading-snug` |
| 입력 카드 | `bg-white rounded-2xl border border-[var(--sheet-rule)] p-4` |
| 입력 행 | `text-[15px] flex items-center` |
| 캐럿(텍스트 뒤) | `inline-block w-[1.5px] h-[18px] bg-[var(--sheet-accent)] ml-0.5` |
| SheetActions | `pt-2 pb-8 flex flex-col gap-1` |
| 저장 버튼 | `w-full rounded-full bg-[var(--sheet-ink)] text-[var(--sheet)] py-3.5 text-[15px] font-bold` |
| 건너뛰기 버튼 | `w-full py-2 text-[13px] text-[var(--sheet-ink)]/55` |
| 캐럿(placeholder 앞) | `inline-block w-[1.5px] h-[18px] bg-[var(--sheet-accent)] mr-0.5` |
| placeholder | `text-[var(--sheet-ink)]/45` |
| 저장 버튼(비활성) | `w-full rounded-full bg-[var(--sheet-ink)] text-[var(--sheet)] py-3.5 text-[15px] font-bold opacity-50` |

## 표 M — 수치 (`screen-device-name`) · 54행

| 요소 | 목업 인용 | 목업 값 | 구현 파일 | 구현 인용 | 구현 값 | 판정 | 근거 |
|---|---|---|---|---|---|---|---|
| Backdrop | `bg-[#221F33]/45` | #221F33/0.45 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `scrimColor = DesignTokens.Colors.ink(area).copy(alpha = BACKDROP_OPACITY)` · `private const val BACKDROP_OPACITY = 0.45f` | #221F33/0.45 | 일치 | `ModalBottomSheet` 스크림 — 영역 ink 45% |
| Sheet | `bg-[var(--sheet)]` | #EEEDF5 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `containerColor = DesignTokens.Colors.surface(area)` | #EEEDF5 | 일치 | 시트 배경 = 영역 surface(§1.11 PR 모니터 라이트) |
| Sheet | `border-radius:24px 24px 0 0` | 24 24 0 0 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `shape = RoundedCornerShape(topStart = DesignTokens.Radius.cardLarge, topEnd = DesignTokens.Radius.cardLarge)` | 24 24 0 0 | 일치 | 위쪽 두 모서리만 24 — 아래 두 모서리는 인자를 주지 않아 0 |
| Sheet | `text-[var(--sheet-ink)]` | #221F33 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `contentColor = DesignTokens.Colors.ink(area)` | #221F33 | 일치 | 시트 본문 기본 텍스트 색 = 영역 ink |
| Handle 여백 | `pt-2.5` | 10 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `.padding(top = HANDLE_TOP, bottom = HANDLE_BOTTOM)` · `private val HANDLE_TOP = 10.dp` | 10 | 일치 | Handle 위 여백 |
| Handle 여백 | `pb-1.5` | 6 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `.padding(top = HANDLE_TOP, bottom = HANDLE_BOTTOM)` · `private val HANDLE_BOTTOM = 6.dp` | 6 | 일치 | Handle 아래 여백 |
| Handle 막대 | `width:36px` | 36 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `.size(width = HANDLE_WIDTH, height = HANDLE_HEIGHT)` · `private val HANDLE_WIDTH = 36.dp` | 36 | 일치 | 막대 너비 |
| Handle 막대 | `height:4px` | 4 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `.size(width = HANDLE_WIDTH, height = HANDLE_HEIGHT)` · `private val HANDLE_HEIGHT = 4.dp` | 4 | 일치 | 막대 높이 |
| Handle 막대 | `border-radius:9999px` | 9999 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `.clip(CircleShape) .background(DesignTokens.Colors.rule(area))` | 9999 | 일치 | 막대 라운드 — `CircleShape`(완전 둥근 모서리) |
| Handle 막대 | `background:var(--sheet-rule)` | #D8D5E4 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `.background(DesignTokens.Colors.rule(area))` | #D8D5E4 | 일치 | 막대 색 = 영역 rule |
| Sheet 본문 | `px-6` | 24 | `android/app/src/main/java/com/dlddu/pocketaide/ui/DeviceNameSheet.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `.padding(horizontal = SheetDefaults.horizontalPadding)` · `val horizontalPadding: Dp = DesignTokens.Spacing.xxl` | 24 | 일치 | 시트 좌우 여백 |
| Sheet 본문 | `gap-4` | 16 | `android/app/src/main/java/com/dlddu/pocketaide/ui/DeviceNameSheet.kt` | `verticalArrangement = Arrangement.spacedBy(DesignTokens.Spacing.lg)` | 16 | 일치 | 시트 스택 간격 = `Spacing.lg` |
| SheetHeader | `pt-2` | 8 | `android/app/src/main/java/com/dlddu/pocketaide/ui/DeviceNameSheet.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `Modifier.padding(top = SheetDefaults.titleTopPadding)` · `val titleTopPadding: Dp = DesignTokens.Spacing.sm` | 8 | 일치 | 제목 위 여백 |
| 제목 | `text-[18px]` | 18 | `android/app/src/main/java/com/dlddu/pocketaide/ui/DeviceNameSheet.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `style = DesignTokens.Typography.style(SheetDefaults.titleSize, FontWeight.Bold).copy(letterSpacing = TITLE_TRACKING)` · `val titleSize = 18.sp` | 18 | 일치 | 시트 제목 크기 |
| 제목 | `font-bold` | bold | `android/app/src/main/java/com/dlddu/pocketaide/ui/DeviceNameSheet.kt` | `style = DesignTokens.Typography.style(SheetDefaults.titleSize, FontWeight.Bold).copy(letterSpacing = TITLE_TRACKING)` | bold | 일치 | 시트 제목 굵기 |
| 제목 | `tracking-tight` | -0.025em | `android/app/src/main/java/com/dlddu/pocketaide/ui/DeviceNameSheet.kt` | `.copy(letterSpacing = TITLE_TRACKING)` · `private val TITLE_TRACKING = (-0.5).sp` | -0.5 | 일치 | 제목 자간 — −0.025em × 18 = −0.45, 0.1sp 단위로 −0.5 |
| 설명 | `text-[13px]` | 13 | `android/app/src/main/java/com/dlddu/pocketaide/ui/DeviceNameSheet.kt` | `style = DesignTokens.Typography.style(DesignTokens.Typography.bodySm).copy(lineHeight = DESCRIPTION_LINE_HEIGHT)` | 13 | 일치 | 설명 크기 = `Typography.bodySm` |
| 설명 | `mt-1` | 4 | `android/app/src/main/java/com/dlddu/pocketaide/ui/DeviceNameSheet.kt` | `verticalArrangement = Arrangement.spacedBy(DESCRIPTION_GAP)` · `private val DESCRIPTION_GAP = DesignTokens.Spacing.xs` | 4 | 일치 | 제목 ↔ 설명 간격 = `Spacing.xs` |
| 설명 | `text-[var(--sheet-ink)]/60` | #221F33/0.6 | `android/app/src/main/java/com/dlddu/pocketaide/ui/DeviceNameSheet.kt` | `color = ink.copy(alpha = 0.6f)` · `val ink = DesignTokens.Colors.ink(area)` | #221F33/0.6 | 일치 | 설명 색 = 영역 ink 60% |
| 설명 | `leading-snug` | 1.375 | `android/app/src/main/java/com/dlddu/pocketaide/ui/DeviceNameSheet.kt` | `.copy(lineHeight = DESCRIPTION_LINE_HEIGHT)` · `private val DESCRIPTION_LINE_HEIGHT = 1.375.em` | 1.375 | 일치 | 설명 줄 높이 = 글자 크기의 1.375배 |
| 입력 카드 | `bg-white` | #FFFFFF | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Card.kt` | `.background(DesignTokens.Colors.card(area))` | #FFFFFF | 일치 | 카드 배경 = 영역 card |
| 입력 카드 | `rounded-2xl` | 16 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Card.kt` | `val shape = RoundedCornerShape(padding.radius)` · `Medium(DesignTokens.Spacing.lg, DesignTokens.Radius.card)` | 16 | 일치 | 카드 라운드 — `CardPadding.Medium` 의 radius |
| 입력 카드 | `border` | 1 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Card.kt` | `width = if (emphasized) EMPHASIZED_BORDER_WIDTH else BORDER_WIDTH` · `private val BORDER_WIDTH = 1.dp` | 1 | 일치 | 보더 두께(강조 아님) |
| 입력 카드 | `border-[var(--sheet-rule)]` | #D8D5E4 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Card.kt` | `color = if (emphasized) DesignTokens.Colors.accent(area) else DesignTokens.Colors.rule(area)` | #D8D5E4 | 일치 | 보더 색 = 영역 rule(강조 아님) |
| 입력 카드 | `p-4` | 16 | `android/app/src/main/java/com/dlddu/pocketaide/ui/DeviceNameSheet.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Card.kt` | `Card(area = area, padding = CardPadding.Medium, modifier = Modifier.fillMaxWidth())` · `Medium(DesignTokens.Spacing.lg, DesignTokens.Radius.card)` · `.padding(padding.value)` | 16 | 일치 | 카드 안쪽 여백 = `CardPadding.Medium` |
| 입력 행 | `text-[15px]` | 15 | `android/app/src/main/java/com/dlddu/pocketaide/ui/DeviceNameSheet.kt` | `textStyle = DesignTokens.Typography.style(DesignTokens.Typography.bodyLg)` | 15 | 일치 | 입력 글자 크기 = `Typography.bodyLg` |
| 캐럿(텍스트 뒤) | `bg-[var(--sheet-accent)]` | #5B4DB8 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/PlainTextField.kt` · `android/app/src/main/java/com/dlddu/pocketaide/ui/DeviceNameSheet.kt` | `cursorBrush = SolidColor(cursorColor)` · `cursorColor = DesignTokens.Colors.accent(area)` | #5B4DB8 | 일치 | 캐럿 색 = 영역 accent(목업 `--sheet-accent`) |
| 캐럿(텍스트 뒤) | `w-[1.5px]` | 1.5 | — | — | — | 허용 S20 | 구현(`BasicTextField` 기본 커서)이 커서 폭 수식을 갖고 있지 않다 — Compose 커서 폭은 플랫폼 고정 |
| 캐럿(텍스트 뒤) | `h-[18px]` | 18 | — | — | — | 허용 S20 | 구현이 커서 높이 수식을 갖고 있지 않다 — Compose 커서 높이는 글자 줄 높이를 따라 정해진다 |
| 캐럿(텍스트 뒤) | `ml-0.5` | 2 | — | — | — | 허용 S20 | 캐럿 앞 여백 — Compose 커서는 텍스트 바로 뒤에 그려 여백 인자가 없다 |
| SheetActions | `pt-2` | 8 | `android/app/src/main/java/com/dlddu/pocketaide/ui/DeviceNameSheet.kt` | `Modifier.padding(top = DesignTokens.Spacing.sm, bottom = ACTIONS_BOTTOM)` | 8 | 일치 | 액션 묶음 위 여백 = `Spacing.sm` |
| SheetActions | `pb-8` | 32 | `android/app/src/main/java/com/dlddu/pocketaide/ui/DeviceNameSheet.kt` | `Modifier.padding(top = DesignTokens.Spacing.sm, bottom = ACTIONS_BOTTOM)` · `private val ACTIONS_BOTTOM = DesignTokens.Spacing.xxl + DesignTokens.Spacing.sm` | 24+8 | 불일치 | 액션 아래 여백 = `Spacing.xxl`(24) + `Spacing.sm`(8) = 32 — 값은 목업과 같지만 단일 수식이 아닌 합이다 |
| SheetActions | `gap-1` | 4 | `android/app/src/main/java/com/dlddu/pocketaide/ui/DeviceNameSheet.kt` | `verticalArrangement = Arrangement.spacedBy(ACTIONS_GAP)` · `private val ACTIONS_GAP = DesignTokens.Spacing.xs` | 4 | 일치 | 액션 간격 = `Spacing.xs` |
| 저장 버튼 | `bg-[var(--sheet-ink)]` | #221F33 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `.background(DesignTokens.Colors.ink(area))` | #221F33 | 일치 | 1차 액션 배경 = 영역 ink |
| 저장 버튼 | `text-[var(--sheet)]` | #EEEDF5 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `color = DesignTokens.Colors.surface(area)` | #EEEDF5 | 일치 | 1차 액션 라벨 색 = 영역 surface |
| 저장 버튼 | `rounded-full` | full | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `.clip(CircleShape)` | full | 일치 | 1차 액션 라운드 — `CircleShape` |
| 저장 버튼 | `py-3.5` | 14 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `.padding(vertical = ACTION_VERTICAL_PADDING)` · `private val ACTION_VERTICAL_PADDING = 14.dp` | 14 | 일치 | 1차 액션 상하 안쪽 여백 |
| 저장 버튼 | `text-[15px]` | 15 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `style = DesignTokens.Typography.style(DesignTokens.Typography.bodyLg, FontWeight.Bold)` | 15 | 일치 | 1차 액션 라벨 크기 = `Typography.bodyLg` |
| 저장 버튼 | `font-bold` | bold | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `style = DesignTokens.Typography.style(DesignTokens.Typography.bodyLg, FontWeight.Bold)` | bold | 일치 | 1차 액션 라벨 굵기 |
| 건너뛰기 버튼 | `py-2` | 8 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `.padding(vertical = verticalPadding)` · `val cancelVerticalPadding: Dp = DesignTokens.Spacing.sm` | 8 | 일치 | 2차 액션 상하 여백 = `Spacing.sm` |
| 건너뛰기 버튼 | `text-[13px]` | 13 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `style = DesignTokens.Typography.style(DesignTokens.Typography.bodySm)` | 13 | 일치 | 2차 액션 라벨 크기 = `Typography.bodySm` |
| 건너뛰기 버튼 | `text-[var(--sheet-ink)]/55` | #221F33/0.55 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `color = DesignTokens.Colors.ink(area).copy(alpha = 0.55f)` | #221F33/0.55 | 일치 | 2차 액션 라벨 색 = 영역 ink 55% |
| 캐럿(placeholder 앞) | `bg-[var(--sheet-accent)]` | #5B4DB8 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/PlainTextField.kt` · `android/app/src/main/java/com/dlddu/pocketaide/ui/DeviceNameSheet.kt` | `cursorBrush = SolidColor(cursorColor)` · `cursorColor = DesignTokens.Colors.accent(area)` | #5B4DB8 | 일치 | 캐럿 색 = 영역 accent(목업 `--sheet-accent`) |
| 캐럿(placeholder 앞) | `w-[1.5px]` | 1.5 | — | — | — | 허용 S20 | 구현(`BasicTextField` 기본 커서)이 커서 폭 수식을 갖고 있지 않다 — Compose 커서 폭은 플랫폼 고정 |
| 캐럿(placeholder 앞) | `h-[18px]` | 18 | — | — | — | 허용 S20 | 구현이 커서 높이 수식을 갖고 있지 않다 — Compose 커서 높이는 글자 줄 높이를 따라 정해진다 |
| 캐럿(placeholder 앞) | `mr-0.5` | 2 | — | — | — | 허용 S20 | 캐럿 뒤 여백 — Compose 커서는 텍스트와 이어 그려 여백 인자가 없다 |
| placeholder | `text-[var(--sheet-ink)]/45` | #221F33/0.45 | `android/app/src/main/java/com/dlddu/pocketaide/ui/DeviceNameSheet.kt` | `placeholderColor = ink.copy(alpha = 0.45f)` · `val ink = DesignTokens.Colors.ink(area)` | #221F33/0.45 | 일치 | placeholder 색 = 영역 ink 45% |
| 저장 버튼(비활성) | `bg-[var(--sheet-ink)]` | #221F33 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `.background(DesignTokens.Colors.ink(area))` | #221F33 | 일치 | 1차 액션 배경 = 영역 ink |
| 저장 버튼(비활성) | `text-[var(--sheet)]` | #EEEDF5 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `color = DesignTokens.Colors.surface(area)` | #EEEDF5 | 일치 | 1차 액션 라벨 색 = 영역 surface |
| 저장 버튼(비활성) | `rounded-full` | full | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `.clip(CircleShape)` | full | 일치 | 1차 액션 라운드 — `CircleShape` |
| 저장 버튼(비활성) | `py-3.5` | 14 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `.padding(vertical = ACTION_VERTICAL_PADDING)` · `private val ACTION_VERTICAL_PADDING = 14.dp` | 14 | 일치 | 1차 액션 상하 안쪽 여백 |
| 저장 버튼(비활성) | `text-[15px]` | 15 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `style = DesignTokens.Typography.style(DesignTokens.Typography.bodyLg, FontWeight.Bold)` | 15 | 일치 | 1차 액션 라벨 크기 = `Typography.bodyLg` |
| 저장 버튼(비활성) | `font-bold` | bold | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `style = DesignTokens.Typography.style(DesignTokens.Typography.bodyLg, FontWeight.Bold)` | bold | 일치 | 1차 액션 라벨 굵기 |
| 저장 버튼(비활성) | `opacity-50` | 0.5 | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `.alpha(if (enabled) 1f else DISABLED_OPACITY)` · `private const val DISABLED_OPACITY = 0.5f` | 0.5 | 일치 | 이름이 비면 저장 1차 액션이 50% 불투명도로 비활성 |

## 표 S — 요소 순서·유무 (`screen-device-name`) · 11행

행 순서가 목업 시트의 위 → 아래 순서다.

| # | 목업 요소 | 목업 인용 | 구현 파일 | 구현 인용 | 판정 | 근거 |
|---|---|---|---|---|---|---|
| 1 | Backdrop | `<div class="absolute inset-0 bg-[#221F33]/45 z-20">` | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `scrimColor = DesignTokens.Colors.ink(area).copy(alpha = BACKDROP_OPACITY)` | 일치 | `ModalBottomSheet` 스크림이 시트 뒤 화면 전체(창)를 덮는다 |
| 2 | Sheet | `<div class="absolute bottom-0 inset-x-0 bg-[var(--sheet)] text-[var(--sheet-ink)] z-40"` | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `ModalBottomSheet(` | 일치 | 목업 시트는 탭 화면 위를 덮고 화면 바닥에 붙는다. 구현은 `ModalBottomSheet` 가 별도 창으로 떠 화면 바닥에 붙는다 |
| 3 | Handle | `<!-- Handle -->` | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `dragHandle = { Handle(area) }` | 일치 | 시트 맨 위(`dragHandle` 슬롯) |
| 4 | 제목 | `<h2 class="text-[18px] font-bold tracking-tight">` | `android/app/src/main/java/com/dlddu/pocketaide/ui/DeviceNameSheet.kt` | `"이 기기 이름",` | 일치 | SheetHeader 첫 자식 |
| 5 | 설명 | `<p class="text-[13px] mt-1 text-[var(--sheet-ink)]/60 leading-snug">` | `android/app/src/main/java/com/dlddu/pocketaide/ui/DeviceNameSheet.kt` | `"푸시를 받는 기기를 구분하는 이름이에요.",` | 일치 | 제목 아래 |
| 6 | 입력 카드 | `<div class="bg-white rounded-2xl border border-[var(--sheet-rule)] p-4">` | `android/app/src/main/java/com/dlddu/pocketaide/ui/DeviceNameSheet.kt` · `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Card.kt` | `Card(area = area, padding = CardPadding.Medium, modifier = Modifier.fillMaxWidth())` | 일치 | 설명 아래, 카드 하나 |
| 7 | 입력 필드 | `<div class="text-[15px] flex items-center">` | `android/app/src/main/java/com/dlddu/pocketaide/ui/DeviceNameSheet.kt` | `PlainTextField(` | 일치 | 카드 안, 한 줄 입력(첫 프레임은 기기 모델명 기본값 · 둘째 프레임은 비었을 때 placeholder) |
| 8 | SheetActions | `<div class="pt-2 pb-8 flex flex-col gap-1">` | `android/app/src/main/java/com/dlddu/pocketaide/ui/DeviceNameSheet.kt` | `Modifier.padding(top = DesignTokens.Spacing.sm, bottom = ACTIONS_BOTTOM)` | 일치 | 입력 카드 아래 액션 묶음 |
| 9 | 저장(1차 액션) | `저장` | `android/app/src/main/java/com/dlddu/pocketaide/ui/DeviceNameSheet.kt` | `label = "저장",` | 일치 | 전폭 채움 1차 액션 |
| 10 | 건너뛰기(2차 액션) | `건너뛰기` | `android/app/src/main/java/com/dlddu/pocketaide/ui/DeviceNameSheet.kt` | `SheetCancelButton(` | 일치 | 글자만 있는 2차 액션, 맨 아래 |
| 11 | 시트 바닥 자리 | `<div class="absolute bottom-0 inset-x-0 bg-[var(--sheet)]` | `android/app/src/main/java/com/dlddu/pocketaide/designsystem/components/Sheet.kt` | `ModalBottomSheet(` | 일치 | 시트는 화면 바닥에 붙고 그 위가 입력 카드·액션 |


## 검산

레포 루트에서 실행한다. 출력이 `ok` 한 줄이면 표가 현재 목업·구현·허용목록과 맞다.

```bash
python3 - <<'EOF'
import json, re, pathlib
from html.parser import HTMLParser
P = pathlib.Path
text = P("docs/mockups/_structure-map.md").read_text()
D = "android/app/src/main/java/com/dlddu/pocketaide/"
SCREENS = [
    {"slug": "screen-affirmations-priority-edit", "area": "Affirmations", "roots": ["style=border-radius:24px 24px 0 0"], "backdrop": "bg-[#2E251A]/45",
     "fwd": [(D + "affirmations/PriorityEditSheet.kt", None, None),
             (D + "designsystem/components/Sheet.kt", None, None),
             (D + "designsystem/components/FilterPills.kt", None, None)]},
    {"slug": "screen-affirmations", "area": "Affirmations", "svg": True,
     "roots": ["px-5 pt-3 pb-2", "overflow-y-auto scroll px-5 pt-2 pb-6"],
     "fwd": [(D + "affirmations/AffirmationsScreen.kt", None, None),
             (D + "designsystem/components/ScreenHeader.kt", None, None),
             (D + "designsystem/components/Card.kt", None, None),
             (D + "designsystem/components/SwipeToDelete.kt", None, None),
             (D + "designsystem/components/AreaLabel.kt", None, None)]},
    {"slug": "screen-scratchpad", "area": "Scratchpad", "svg": True, "css": ["card", "stamp"],
     "roots": ["px-5 pt-3 pb-3", "overflow-y-auto scroll px-5 pt-1 pb-6"],
     "fwd": [(D + "scratchpad/ScratchpadScreen.kt", None, None),
             (D + "designsystem/components/ScreenHeader.kt", None, None),
             (D + "designsystem/components/SwipeToDelete.kt", None, None),
             (D + "designsystem/components/AreaLabel.kt", None, None)]},
    {"slug": "screen-todo-work", "area": "Work", "svg": True, "css": ["stamp", "check", "done"],
     "roots": ["h-[3px] bg-[var(--slate)]", "px-5 pt-3 pb-3", "overflow-y-auto scroll px-5 pt-2 pb-6"],
     "skip": ["private val PERSONAL_CHECK_SIZE = 24.dp", "private val PERSONAL_SECTION_TITLE_SIZE = 14.sp", "private val PRIORITY_TAG_SIZE = 10.sp",
              "private val PRIORITY_TAG_TRACKING = 0.5.sp", "private val PRIORITY_TAG_BOTTOM = 2.dp", "private val CHIP_GAP = 6.dp",
              "private val CHIP_BORDER = 1.dp", "private val CALENDAR_ICON_SIZE = 11.dp"],
     "fwd": [(D + "todos/TodoListScreen.kt", None, None),
             (D + "todos/TodoRowParts.kt", None, "@Composable internal fun TodoPriorityTag"),
             (D + "todos/TodoAreaStyle.kt", None, None),
             (D + "todos/TodoRowMeta.kt", None, None),
             (D + "designsystem/components/ScreenHeader.kt", None, None),
             (D + "designsystem/components/SwipeToDelete.kt", None, None),
             (D + "designsystem/components/AreaLabel.kt", None, None)]},
    # Sheet.kt·Card.kt 는 이 화면이 쓰지 않는 상수(destructive stroke·강조 보더·여백 프리셋)가 있어
    # 정방향 대상에서 뺀다 — 이 화면의 시트·카드 수치는 역방향(목업 → 구현) 행이 전수 대조한다.
    {"slug": "screen-device-name", "area": "PrMonitor", "roots": ["style=border-radius:24px 24px 0 0"], "backdrop": "bg-[#221F33]/45",
     "fwd": [(D + "ui/DeviceNameSheet.kt", None, None),
             (D + "designsystem/components/PlainTextField.kt", None, None)]},
]
part = lambda h: text.split(f"## {h}", 1)[1].split("\n## ", 1)[0]
cells = lambda body: [[c.strip() for c in r.strip("|").split(" | ")] for r in re.findall(r"^\| .*\|$", body, re.M)[1:]]
head = lambda k, slug: rf"^## 표 {k} — [^\n]*\(`{re.escape(slug)}`\)"
table = lambda k, slug: cells(re.split(head(k, slug), text, maxsplit=1, flags=re.M)[1].split("\n## ", 1)[0])
bt = lambda c: re.findall(r"`([^`]+)`", c)
ws = lambda s: re.sub(r"\s+", " ", s)
src = {}
def code(path):
    if path not in src:
        src[path] = ws(P(path).read_text())
    return src[path]
errs = []
VOID = {"br", "img", "input", "meta", "link", "hr", "path", "rect", "circle"}
MEAS = re.compile(r"-?(p[xytblr]?|m[xytblr]?|gap|w|h|top|left|space-[xy])-\d+(\.\d+)?|h-px|[wh]-\[[\d.]+px\]|opacity-\d+|text-\[[\d.]+px\]"
                  r"|font-(bold|semibold|medium)|rounded(-.+)?|border(-.+)?|ring-.+|divide-[xy]|(bg|text|divide)-(\[.+\]|white|stone-\d+)(/\d+)?"
                  r"|leading-.+|tracking-.+|serif|uppercase|animate-pulse")
num = lambda x: ("%g" % float(x))
STONE = {"white": "#FFFFFF", "stone-300": "#D6D3D1", "stone-400": "#A8A29E", "stone-500": "#78716C", "stone-600": "#57534E"}
NUM = r"(?<![\w.#])-?\d+(?:\.\d+)?"
nums = lambda s: {float(x) for x in re.findall(NUM, re.sub(r"#[0-9A-Fa-f]{6}", "", s))}
# --- Kotlin 상수 해석: `val NAME = 6.dp` · `= (-8).dp` · `= 0.3f` · `= DesignTokens.Spacing.xs` ---
consts = {}
def load_consts(paths):
    lit = re.compile(r"\bval (\w+)(?:: \w+)? = (\(?-?\d[\d.]*\)?)(?:\.(?:dp|sp|em)|f)?(?![\w.])")
    ali = re.compile(r"\bval (\w+)(?:: \w+)? = (?:DesignTokens\.)?(?:Spacing|Radius|Typography)\.(\w+)(?![\w.(])")
    for p in paths:
        s = code(p)
        for n, v in lit.findall(s):
            consts[n] = v.strip("()")
    for _ in range(3):
        for p in paths:
            for n, a in ali.findall(code(p)):
                if a in consts:
                    consts[n] = consts[a]
def resolve(q):
    ids = re.findall(r"\b([A-Za-z_]\w*)\b(?!\()", q)
    return q + " " + " ".join(consts[i] for i in ids if i in consts)
pal = {}
pal_src = code(D + "designsystem/GeneratedPalettes.kt")
light = pal_src.split("val light", 1)[1].split("val dark", 1)[0]
for chunk in light.split("Area.")[1:]:
    pal[re.match(r"\w+", chunk).group(0)] = dict(re.findall(r"(\w+) = Color\(0xFF(\w{6})\)", chunk))
VER = r"일치|불일치|기본값 일치|목업 대기|허용 S\d+"
dev = set(re.findall(r"^### (S\d+) ", P("docs/mockups/_deviations.md").read_text(), re.M))
KEYS = {"bold": "FontWeight.Bold", "semibold": "FontWeight.SemiBold", "medium": "FontWeight.Medium", "regular": "FontWeight.Normal",
        "serif": "Family.Serif", "sans": "Family.Sans", "monospace": "FontFamily.Monospace", "uppercase": ".uppercase()"}
def measure(sc):
    html = P(f"docs/mockups/{sc['slug']}.html").read_text()
    root = dict(re.findall(r"--([\w-]+):(#[0-9A-Fa-f]{6})", html))
    # 화면이 `css` 로 지정한 클래스(`.card`·`.stamp`)는 목업 <style> 규칙의 선언 전부를 `style` 선언처럼 잰다
    rules = {k: [d.strip() for d in v.split(";") if d.strip()] for k, v in re.findall(r"\.(\w+)\{([^}]*)\}", html.split("</style>")[0])}
    class Sub(HTMLParser):
        def __init__(self):
            super().__init__(); self.stack = []; self.depth = None; self.out = []; self.frame = -1
        def handle_starttag(self, tag, attrs):
            a = dict(attrs); cls = a.get("class") or ""; st = a.get("style") or ""
            if "frame" in cls.split():
                self.frame += 1
            if tag == "svg" and sc.get("svg"):
                st = f"width:{a['width']}px;height:{a['height']}px"
            if self.depth is not None:
                self.out.append((cls, st))
            elif any(r[6:] in st if r.startswith("style=") else r in cls for r in sc["roots"]) and self.frame in sc.get("frames", [self.frame]):
                self.depth = len(self.stack); self.out.append((cls, st))
            elif sc.get("backdrop") and sc["backdrop"] in cls:
                self.out.append((cls, st))
            if tag not in VOID:
                self.stack.append(tag)
        def handle_endtag(self, tag):
            if tag in VOID:
                return
            while self.stack and self.stack[-1] != tag:
                self.stack.pop()
            if self.stack:
                self.stack.pop()
            if self.depth is not None and len(self.stack) <= self.depth:
                self.depth = None
    sub = Sub(); sub.feed(html)
    want = {}
    for cls, st in sub.out:
        cdecl = {}
        for c in cls.split():
            if c in sc.get("css", ()):
                for d in rules[c]:
                    cdecl[d.split(":")[0]] = d
        if any(c.startswith("tracking-") for c in cls.split()):
            cdecl.pop("letter-spacing", None)
        toks = {t for t in cls.split() if MEAS.fullmatch(t)} | {d.strip() for d in st.split(";") if d.strip()} | set(cdecl.values())
        if toks:
            want.setdefault(cls or "style=" + st, set()).update(toks)
    def color(c):
        m = re.fullmatch(r"(?:\[var\(--([\w-]+)\)\]|\[(#[0-9A-Fa-f]{6})\]|(white|stone-\d+))(?:/(\d+))?", c)
        if not m:
            return None
        hexv = root.get(m.group(1)) if m.group(1) else m.group(2) or STONE.get(m.group(3))
        return hexv.upper() + ("/" + num(int(m.group(4)) / 100) if m.group(4) else "")
    def conv(t):
        m = re.fullmatch(r"(-?)(?:p[xytblr]?|m[xytblr]?|gap|w|h|top|left|space-[xy])-(\d+(?:\.\d+)?)", t)
        if m:
            return num(float(m.group(1) + m.group(2)) * 4)
        m = re.fullmatch(r"(?:text|[wh])-\[([\d.]+)px\]", t)
        if m:
            return num(m.group(1))
        m = re.fullmatch(r"opacity-(\d+)", t)
        if m:
            return num(int(m.group(1)) / 100)
        fixed = {"rounded-md": "6", "rounded-xl": "12", "rounded-2xl": "16", "rounded-full": "full", "border": "1", "border-t": "top 1", "divide-x": "left 1", "ring-1": "1",
                 "serif": "serif", "h-px": "1", "tracking-wider": "0.05em", "uppercase": "uppercase", "animate-pulse": "0.5", "border-dashed": "dashed", "leading-none": "1", "leading-snug": "1.375", "leading-relaxed": "1.625", "tracking-tight": "-0.025em",
                 "letter-spacing:.04em": "0.04em", "tracking-wide": "0.025em", "border-l-[3px]": "left 3", "border-l-[#C2554F]": "left #C2554F",
                 "border-y": "y 1", "border-r": "right 1", "background:transparent": "transparent",
                 "width:36px": "36", "height:4px": "4", "border-radius:9999px": "9999", "border-radius:24px 24px 0 0": "24 24 0 0",
                 "background:var(--rule)": root["rule"].upper(), "opacity:.5": "0.5",
                 "font-family:'SF Pro Display',serif": "sans", "font-family:'SF Mono','Menlo',monospace": "monospace", "letter-spacing:.05em": "0.05em",
                 "box-shadow:0 -8px 24px -4px rgba(28,38,36,.18)": "0 -8 24 -4 rgba(28,38,36,.18)"}
        if t in fixed:
            return fixed[t]
        m = re.fullmatch(r"background:(#[0-9A-Fa-f]{6})", t)
        if m:
            return m.group(1).upper()
        m = re.fullmatch(r"background:var\(--([\w-]+)\)", t)
        if m:
            return root[m.group(1)].upper()
        m = re.fullmatch(r"border:([\d.]+)px solid var\(--([\w-]+)\)", t)
        if m:
            return m.group(1) + " " + root[m.group(2)].upper()
        m = re.fullmatch(r"(?:width|height):([\d.]+)px", t)
        if m:
            return num(m.group(1))
        m = re.fullmatch(r"font-(bold|semibold|medium)", t)
        if m:
            return m.group(1)
        m = re.fullmatch(r"(?:rounded|border)-\[([\d.]+)px\]", t)
        if m:
            return num(m.group(1))
        m = re.fullmatch(r"(?:leading|tracking)-\[([\d.]+(?:em)?)\]", t)
        if m:
            return m.group(1)
        m = re.fullmatch(r"(?:bg|text|border|ring|divide)-(.+)", t)
        return color(m.group(1)) if m else None
    def same(el, mv, iv):
        if mv.endswith("em") and iv.endswith("em"):
            return float(mv[:-2]) == float(iv[:-2])
        if mv.endswith("em") and iv != "—":
            size = [float(conv(t)) for t in want.get(el, ()) if t.startswith("text-[") and t.endswith("px]")]
            return bool(size) and round(float(mv[:-2]) * size[0], 1) == float(iv)
        try:
            return float(mv) == float(iv)
        except ValueError:
            return ws(mv) == ws(iv)
    return html, want, conv, same
# --- 대조 ---
tally = {}
for sc in SCREENS:
    slug = sc["slug"]
    html, want, conv, same = measure(sc)
    E, M, S = table("E", slug), table("M", slug), table("S", slug)
    err = lambda s: errs.append(f"[{slug}] {s}")
    files = {x for r in M for x in bt(r[3])} | {x for r in S for x in bt(r[3])} | {f for f, _, _ in sc["fwd"]}
    load_consts(sorted(files | {D + "designsystem/DesignTokens.kt"}))
    label = {}
    for name, sig in E:
        sig = bt(sig)[0]
        label[name] = sig
        if sig not in want:
            err(f"E 잉여 {name}")
    for sig in want:
        if sig not in label.values():
            err(f"E 누락 {sig}")
    covered, quoted = set(), []
    for el, mq, mv, f, iq, iv, ver, why in M:
        row = f"{el} {mq}"
        if not re.fullmatch(VER, ver):
            err(f"판정 {row}: {ver}")
        if ver.startswith("허용") and ver.split()[1] not in dev:
            err(f"허용 {row}: {ver}")
        if mq != "—":
            t = bt(mq)[0]
            if t not in want.get(label.get(el, ""), ()):
                err(f"목업 인용 {row}")
            elif conv(t) != mv:
                err(f"목업 값 {row}: {conv(t)} != {mv}")
            covered.add((label.get(el), t))
            if ver in ("기본값 일치", "목업 대기"):
                err(f"판정 {row}: 목업 인용이 있는데 {ver}")
        elif ver == "일치":
            err(f"판정 {row}: 목업 인용 없이 일치")
        if (iq == "—") != (iv == "—") or (iq == "—") != (f == "—"):
            err(f"구현 열 {row}")
        if iq != "—":
            qs = bt(iq)
            for q in qs:
                if not any(ws(q) in code(x) for x in bt(f)):
                    err(f"구현 인용 {row}: {q}")
                quoted.append(ws(q))
            joined = " ".join(resolve(q) for q in qs)
            if not (nums(iv) <= nums(joined) | {abs(x) for x in nums(joined)} | {0.0}) and not (iv == "9999" and "CircleShape" in joined):
                err(f"구현 값 {row}: {iv}")
            slots = re.findall(r"Colors\.(surface|ink|accent|rule|soft|card|destructive)\(", joined)
            hexes = {"#" + pal[sc["area"]][s].upper() for s in slots} | ({"#FFFFFF"} if "Color.White" in joined else set())
            for h in re.findall(r"#[0-9A-Fa-f]{6}", iv):
                if h not in hexes:
                    err(f"구현 색 {row}: {h}")
            if iv in KEYS and KEYS[iv] not in joined:
                err(f"구현 값 {row}: {iv}")
            if iv == "full" and "Circle" not in joined:
                err(f"구현 값 {row}: full")
        eq = iv != "—" and mv != "—" and same(label.get(el, ""), mv, iv)
        if eq != (ver in ("일치", "기본값 일치")) and not ver.startswith("허용") and ver not in ("목업 대기", "불일치"):
            err(f"판정 {row}: {mv} vs {iv} 인데 {ver}")
        if ver == "불일치" and eq:
            err(f"판정 {row}: 값이 같은데 불일치")
    for sig, toks in want.items():
        for t in sorted(toks):
            if (sig, t) not in covered:
                err(f"M 누락 {sig} :: {t}")
    allq = " ".join(quoted)
    for f, start, end in sc["fwd"]:
        body = code(f)
        if end:
            body = body.split(end)[0]
        for sk in sc.get("skip", ()):
            body = body.replace(ws(sk), "")
        body = re.sub(r"placeholderColor = ink\.copy\(alpha = 0\.45f\),", "", body)
        snips = set(re.findall(r"\bval (\w+)(?:: \w+)? = (?:\d|\(-?\d)", body)) | set(re.findall(r"DesignTokens\.(?:Spacing|Radius)\.\w+", body)) \
            | set(re.findall(r"DesignTokens\.Typography\.(?:caption\w+|body\w*|title\w+|h\d)\b", body)) | set(re.findall(r"alpha = [\d.]+f", body))
        for snip in sorted(snips):
            if snip not in allq:
                err(f"정방향 누락 {f}: {snip}")
    for n, name, mq, f, iq, ver, why in S:
        if not re.fullmatch(r"일치|불일치|목업 대기|허용 S\d+", ver):
            err(f"S 판정 {n}: {ver}")
        for q in bt(mq):
            if q not in html:
                err(f"S 목업 인용 {n}: {q}")
        if (iq == "—") != (f == "—"):
            err(f"S 구현 열 {n}")
        for q in bt(iq) if iq != "—" else []:
            if ws(q) not in code(bt(f)[0]):
                err(f"S 구현 인용 {n}: {q}")
    for k, rows, col in (("M", M, 6), ("S", S, 5)):
        for r in rows:
            key = (slug, k, r[col].split()[0] if r[col].startswith("허용") else r[col])
            tally[key] = tally.get(key, 0) + 1
    for k, rows in (("E", E), ("M", M), ("S", S)):
        if not re.search(head(k, slug) + rf" · {len(rows)}행$", text, re.M):
            err(f"행 수 표 {k}: {len(rows)}")
for s, t, v, n in cells(part("집계")):
    if tally.pop((bt(s)[0], t, v), 0) != int(n):
        errs.append(f"집계 {s} {t} {v}")
errs += [f"집계 누락 {k}" for k in tally]
print("\n".join(errs) or "ok")
EOF
```
