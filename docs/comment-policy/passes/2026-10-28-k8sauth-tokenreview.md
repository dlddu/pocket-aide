# 주석 필요성 판정 — k8sauth TokenReview

- 대상: reconciler task `rct_20261106-0001` (모델 `tbm_pocket-aide-comment-necessity`)
- 판정일: 2026-10-28 (원장 행의 판정일) · 원장 행: `docs/comment-policy/ledger.md` L 표면 `backend/internal/k8sauth/tokenreview.go`

## 제거 목록

- 없음 — 이 범위의 9줄은 모두 클러스터 런타임 제약이라 코드·이름에 드러나지 않는다.

## 유지 목록

| 주석 묶음 | 유지 사유 한 문장 |
|---|---|
| `Token` 필드 doc 1줄 · `Token()` doc 1줄 | kubelet 이 발급 토큰을 회전시키므로 호출마다 다시 읽어야 하는 클러스터 런타임 제약이라 코드에 드러나지 않는다. |
| `APIServer` doc 1줄 | 이 파드가 클러스터 API 에 자기 ServiceAccount 로 닿는 방식(인클러스터 구성)이라 코드만으로는 알 수 없다. |
| `InClusterAPIServer` doc 1줄 · `InClusterNamespace` doc 1줄 | kubelet 이 파드 에 주는 API 주소·CA·토큰과 네임스페이스를 읽는다는 사실이 이름에 없다. |
| 패키지 doc 1줄 | 이 패키지가 TokenReview API 로 ServiceAccount 토큰을 검증한다는 대상 정의라 용어를 고정한다. |
| `Review` doc 1줄 | 반환값이 `<namespace>/<name>` 형태라는 계약이라 호출부에서 형식을 알 수 없다. |
| `UnmarshalJSON` doc 1줄 | RFC 7519 가 `aud` 를 문자열과 배열 두 형태로 허용하는 외부 규약이라 코드만으론 처리가 헷갈린다. |
| `peekClaims` doc 1줄 | 검증 전 페이로드를 엿보는 것은 TokenReview 호출을 건너뛰기 위한 최적화이고 검증은 TokenReview 가 한다는 구분이라 필요 있다. |
