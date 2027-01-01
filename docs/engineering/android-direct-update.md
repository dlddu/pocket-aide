# 안드로이드 직접 업데이트 — Play 스토어를 열지 않는 갱신

| 항목 | 내용 |
|---|---|
| 상태 | 앱·백엔드 구현됨, **릴리스 빌드에서는 꺼짐**(디버그 빌드는 켜짐). 배포 워크플로 연결은 아직 없다 |
| 최종 수정일 | 2026-12-31 |
| 켜는 결정 | 소유자. 아래 「켜기 전에 정할 것」 |

## 1. 고른 경로와 이유

앱은 React Native 가 아니라 네이티브 Kotlin/Compose 다. CodePush 와 Expo Updates 는 React Native 앱의 JS·자산만 바꾸고 네이티브 코드는 바꾸지 못하므로, 이 앱에는 바꿀 대상이 없다. CodePush 는 2025-03-31 에 서비스가 끝났고 저장소도 보관됐다. 앱 전체를 바꾸는 길은 새 APK 를 시스템 `PackageInstaller` 에 넘기는 것이다.

| 경로 | 기존 설치본 | 판단 |
|---|---|---|
| Play 가 앱 서명 키로 서명한 universal APK 를 받아 게시 | 같은 서명이라 그 위에 설치되고 데이터가 남는다 | **채택** |
| CI 의 업로드 키로 서명한 APK | Play 설치본과 서명이 달라 삭제 후 재설치해야 한다 — 로그인·설정이 사라진다 | 쓰지 않는다 |
| Play App Signing 키 교체·반출 | 키 변경이다 | 쓰지 않는다 |
| Play 인앱 업데이트 API | 가능하지만 Play 를 거친다 | 요구와 다르다. 정책을 지키는 대안 |

## 2. 흐름

1. `android-distribute.yml` 이 AAB 를 Play 에 올린다(그대로). 게시 단계 `scripts/ci/publish-direct-update.sh` 는 `generatedapks` API 로 Play 가 서명한 universal APK 를 받아 `PUT /api/app-releases/{version}` 로 올린다 — 워크플로에 이 단계를 잇는 변경은 `workflows` 권한이 필요해 따로 남았다. 백엔드는 이 저장소 main 의 그 워크플로가 받은 GitHub OIDC 토큰만 받는다. 최신 5개만 남긴다.
2. 앱은 화면에 있는 동안 15초마다 `PUT /api/app-update/installation` 으로 자기 버전을 알리고, 새 릴리스와 진행 중인 요청을 받는다. 꺼진 빌드는 화면에 나올 때 한 번 버전만 알린다.
3. 사람이 배너의 「업데이트」를 누르거나, 외부 호출자(homelab-k3s-mcp)가 `POST /api/external/app-updates` 로 요청한다. 둘은 같은 요청 하나로 모인다. 호출자는 자기를 등록한 사람의 기기와 게시된 버전만 고를 수 있고 URL 은 받지 않는다.
4. 앱이 내려받아 크기·SHA-256 → 앱 ID → 서명 → 버전 → 최소 SDK 순으로 확인하고 시스템에 넘긴다. Android 12 이상에서도 `USER_ACTION_REQUIRED` 로 시스템 확인 창을 항상 띄운다.
5. 새 버전이 교체 직후(`MY_PACKAGE_REPLACED`)나 다음 실행 때 자기 버전을 알리면 그때 `INSTALLED` 가 된다. 앱이 스스로 `INSTALLED` 라고 말하는 요청은 거절한다.

| 상태 | 뜻 |
|---|---|
| `REQUESTED` | 접수. 앱이 아직 가져가지 않았다 |
| `DOWNLOADING` | 받는 중 |
| `AWAITING_USER` | 시스템 확인 대기(`install_permission` 이면 설치 권한 대기) |
| `INSTALLED` | 새 버전이 실제로 실행돼 알려 왔다 |
| `FAILED` · `CANCELLED` · `EXPIRED` | 실패(사유 코드) · 사용자가 거절 · 1시간 동안 진행 없음 |

끝나지 않은 갱신은 설치된 앱을 바꾸지 않는다. 실패·거절 뒤에는 새 요청으로 다시 시도한다.

## 3. 최초 전환과 이후

- **최초 한 번**: 지금 설치본에는 이 기능이 없다. 기능을 켠 빌드를 **Play 로 한 번** 받아야 한다. 삭제는 필요 없다.
- **처음 직접 업데이트할 때**: 시스템 설정에서 이 앱의 「출처를 알 수 없는 앱 설치」를 허용한다.
- **이후**: 배너 또는 채팅 요청 → 시스템 확인 → 교체. Play 로도 계속 업데이트할 수 있다(같은 서명).

## 4. 켜기 전에 정할 것

- **Google Play 정책과 충돌한다.** Play 로 배포하는 앱은 Play 업데이트 외의 방법으로 자신을 갱신할 수 없다([기기 및 네트워크 악용](https://support.google.com/googleplay/android-developer/answer/16559646)). `REQUEST_INSTALL_PACKAGES` 도 허용 용도에 자체 업데이트가 없다([권한 정책](https://support.google.com/googleplay/android-developer/answer/12085295)). 내부 테스트는 표준 심사를 받지 않을 수 있다고만 적혀 있고([안내](https://support.google.com/googleplay/android-developer/answer/9845334)) 면제는 아니다. 앱 삭제나 계정 조치 위험을 소유자가 받아들여야 한다.
- Play Console 의 앱 무결성 자동 보호(설치 출처 확인)가 켜져 있으면 직접 설치한 앱이 실행을 막을 수 있다. 꺼져 있는지 Console 에서 확인한다.
- [개발자 인증](https://developer.android.com/developer-verification)이 2027년에 전 세계로 넓어진다. Play 앱은 대부분 자동 등록되지만 이 패키지의 등록 상태를 Console 에서 확인한다.
- 켜는 방법: 배포 워크플로 연결을 병합하고 저장소 변수 `ANDROID_DIRECT_UPDATE=true` 를 넣는다. 끄려면 지우고 새 빌드를 Play 로 배포한다.

## 5. 검증

- 백엔드: `backend/internal/handlers/app_update_test.go`, `backend/internal/auth/githubactions_test.go`
- 앱 상태 기계: `android/app/src/test/.../appupdate/AppUpdaterTest.kt`
- 실제 교체: `scripts/ci/android-self-update.sh` 가 에뮬레이터에서 2000 → 2001 을 앱 경로와 외부 호출자 경로로 각각 갱신하고, 남은 로그인으로 새 버전이 보고되는지 본다(계측 테스트 워크플로 연결이 남았다). 디버그 서명이라 Play 서명은 다루지 않는다.
