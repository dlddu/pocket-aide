# 2026-10-28 — k8sauth TokenReview 호출 주석 필요성 판정

- **task**: `tbm_pocket-aide-comment-necessity` / `rct_20261106-0001`
- **기준 커밋**: `242f5ba` (줄 번호는 이 커밋 기준)
- **범위**: 원장 `—` 행 L 1행 9줄 — `backend/internal/k8sauth/tokenreview.go` 9줄.
- **결과**: 제거 0줄 · 유지 9줄. 비주석 변경은 없다.

## 제거

없음 — 이 범위의 주석은 모두 필요 사유를 댈 수 있다.

## 유지

| 자리 | 주석 | 필요 사유 |
| --- | --- | --- |
| `backend/internal/k8sauth/tokenreview.go` 1 | 패키지 doc 「verifies Kubernetes ServiceAccount tokens with the cluster's TokenReview API」 | 패키지가 무엇을 검증하는지(발급된 토큰이 아니라 클러스터의 TokenReview) 를 말하는 한 문장 — 지우면 이 패키지가 클라이언트 토큰 파싱 유틸인지 서버 측 검증기인지 구분할 단서가 사라진다 |
| `backend/internal/k8sauth/tokenreview.go` 39 | 「returns this server's own credential for the TokenReview call; it is re-read per call because kubelet rotates it」 | 토큰을 요청마다 다시 읽어야 하는 이유(kubelet 회전) — 지우면 토큰을 한 번 읽어 캐시하도록 바꾸는 사람이 회전된 토큰으로 검증 실패를 낸다 |
| `backend/internal/k8sauth/tokenreview.go` 65, 68 | 「how this pod reaches the cluster's API as its own ServiceAccount」 · 「re-read per call because kubelet rotates it」 | 클러스터 API 접근 자격이 어디에서 오는지(파드 자신의 ServiceAccount) — 지우면 이 요청이 누군가의 토큰인지 이 파드의 것인지 구분할 수 없다 |
| `backend/internal/k8sauth/tokenreview.go` 73 | 「reads the API address, CA and token kubelet gives the pod」 | API 주소·CA·토큰이 모두 kubelet 이 준다는 사실 — 지우면 세 값을 어디서 얻는지(설정 파일인지 쿠버네티스 API인지) 알 수 없다 |
| `backend/internal/k8sauth/tokenreview.go` 100 | 「the namespace kubelet says the pod runs in」 | 네임스페이스를 배포 설정이 아니라 kubelet 응답에서 온다는 사실 — 지우면 하드코딩된 네임스페이스로 바꿔 다른 네임스페이스의 토큰을 검증하게 된다 |
| `backend/internal/k8sauth/tokenreview.go` 123 | 「returns the "<namespace>/<name>" of the ServiceAccount the token was issued to」 | 반환 형식이 이름이 아니라 `네임스페이스/이름` 이라는 계약 — 지우면 호출자가 형식을 잘못 파싱해 잘못된 계정을 권한 판단에 쓴다 |
| `backend/internal/k8sauth/tokenreview.go` 242 | 「accepts both forms RFC 7519 allows for "aud": a string or an array of strings」 | 표준이 두 형식을 모두 허용한다는 사실 — 지우면 배열 `aud` 를 가진 토큰을 정상으로 보고 검증 전에 버린다 |
| `backend/internal/k8sauth/tokenreview.go` 263 | 「reads the unverified payload only to skip TokenReview for tokens that cannot pass it; TokenReview is the verification」 | 미검증 페이로드를 읽는 것이 검증이 아님을 밝히고 검증은 TokenReview 임을 명시 — 지우면 이 코드가 토큰을 검증하는 경로로 오해되어 검증 생략이 되거나, 반대로 페이로드만 믿는 코드로 바뀐다 |
