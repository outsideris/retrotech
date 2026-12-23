# Quality Gate — RetroTech

이 프로젝트의 완료/커밋 가능 판단 기준. 자체 제작 Go 정적 생성기 기준으로 작성했다.

## 사용 가능한 명령

| 명령 | 내용 |
| --- | --- |
| `go run ./cmd/build` | `content/` + `public/` → `dist/` (HTML + feed.xml + 자산) |
| `go run ./cmd/serve` | `dist/` 미리보기. 빈 포트 자동 선택(8080 회피)·URL 출력. `PORT` 로 고정 가능. clean URL |
| `go test ./...` | 단위 + 피드 골든 + **접근성/성능 불변식**(`a11y_perf_test.go`) 테스트 |
| `go vet ./...` | 표준 정적 검사 |
| `go build ./...` | 컴파일 확인 |
| `npx @lhci/cli@0.14.x autorun` | **Lighthouse CI**: `cmd/serve` 자동 기동 → `/`·`/episodes`·에피소드 감사. 설정 `.lighthouserc.json` |
| `go run ./cmd/app -repo .` | 에피소드 에디터 사이드카 단독 기동 → `http://127.0.0.1:49218/_write/`(데스크톱 앱 백엔드) |
| `node --test internal/editor/jstest/*.test.mjs` | 에디터 화면의 규칙(편집 상태·초안 채우기). `internal/editor/assets/` 변경 시 필수 |
| `cd desktop && npm test` | 데스크톱 앱 JS 테스트(`node --test`, 사이드카 재시작 정책 등). `desktop/` 변경 시 필수 |
| `cd desktop && npm run dist` | 에디터 데스크톱 앱 패키징 → `dist/mac-arm64/RetroTech Editor.app`(Go 서버 동봉, 로컬 개발 인증서로 서명, 공증 없음) |

> 별도 lint/format 도구는 두지 않는다(`go vet` + `gofmt` 관례). 사이트 빌드용 npm 스크립트는 없다(에디터 앱의 `desktop/` 만 npm 사용). Lighthouse CI 는 개발/CI 전용(`npx`)이라 산출물 의존성에 영향 없다.
>
> **CI:** GitHub Actions(`.github/workflows/ci.yml`) 가 push(main)/PR 마다 두 잡을 실행한다. ① `test`: `go vet`·`go test`·`go run ./cmd/build`(피드 골든·접근성/성능 불변식·빌드)와 에디터·데스크톱 JS 테스트. ② `lighthouse`: 빌드 후 Lighthouse 감사 — **접근성/SEO/Best-Practices=100 은 하드 게이트**(위반 시 실패), 성능·CLS 는 경고(localhost 절대 타이밍은 비대표적이라). 접근성/성능 검증은 [PERFORMANCE.md](./PERFORMANCE.md) 참고.

## 필수 확인 항목

- [ ] **컴파일/정적검사:** `go build ./...` · `go vet ./...` 통과.
- [ ] **테스트:** `go test ./...` 통과. 특히 **발행된 회차의 계약**(`TestPublishedItemsKeepTheirContract`)과 **피드 형식 골든**. 새 에피소드는 갱신 없이 통과한다. 계약에 기록하는 방법과 일부러 바꿀 때의 절차는 [TESTS.md](./TESTS.md).
- [ ] **빌드:** `go run ./cmd/build` 성공.
- [ ] **RSS 생성:** `dist/feed.xml` 이 생성되고 iTunes 필드가 포함되는지.
- [ ] **정적 산출물:** `dist/` 에 HTML(홈/episodes/404 + 에피소드 전체 편수) + `feed.xml` + `sitemap.xml` + 자산(`assets/styles.<hash>.css` 포함)이 생성되는지. `chapters:` 선언 에피소드가 있으면 `episodes/<id>.chapters.json` 도 생성되는지.
- [ ] **수동 구동 확인:** `go run ./cmd/serve` 로 홈·에피소드·다크모드 토글이 정상 렌더되는지.
- [ ] **접근성/성능(불변식):** `go test ./...` 의 `a11y_perf_test.go` 통과(제목 계층·랜드마크·alt·토글 키보드·lazy iframe·배지 높이·preload 등 마크업).
- [ ] **접근성/성능(Lighthouse):** `npx @lhci/cli@0.14.x autorun` — 접근성/SEO/Best-Practices=100(하드 게이트). CI `lighthouse` 잡과 동일.

## 선택 확인 항목

- [ ] **시각 패리티/회귀:** 주요 페이지 스크린샷 비교(마이그레이션 기준은 참고 빌드 `_ref_dist`). 절차·기준은 [PERFORMANCE.md](./PERFORMANCE.md).
- [ ] **운영 성능 절대값:** 배포 후 `https://retrotech.outsider.dev` 에서 DevTools 트레이스로 LCP/TTFB(로컬은 TTFB≈0 이라 낙관적).

## 면제 / 미검증 조건

- **운영 호스트 설정(압축·캐시 헤더·HTTPS):** 로컬 정적 서버로는 검증 불가. 호스트에서 별도 확인.
- **GA4 수집:** 로컬·CI·프리뷰 빌드는 의도적으로 GA-free. 운영 빌드에 GA4 가 들어가는지는 `cmd/build/deploy_test.go` 와 `scripts/cf-build.sh` 가 확인한다. 방문이 실제로 전송되는지는 배포 후 운영 사이트를 브라우저로 열어 `google-analytics.com/g/collect` 요청으로 확인한다.
- **에디터 앱:** 데이터/HTTP 계층은 `go test ./...`(`internal/editor`), 저장·이동 규칙은 `node --test internal/editor/jstest/*.test.mjs` 로 검증된다. **GUI 픽셀 렌더**는 디스플레이/Electron 헤드리스 제약으로 자동 검증 대상이 아니다 — 변경 시 `cd desktop && npm start`(또는 `.app`)로 수동 확인. 에디터는 사이트 빌드(`cmd/build`)에 포함되지 않아 위 사이트 게이트에 영향 없다.

## 커밋 전 체크

- [ ] `go build`·`go vet`·`go test ./...` 통과(또는 실패/미실행 사유를 worklog·커밋 메시지에 명시).
- [ ] `go run ./cmd/build` 성공.
- [ ] `docs/worklog/YYYY-MM.md` 에 작업 기록 추가.
- [ ] 테스트를 추가/변경했다면 [TESTS.md](./TESTS.md) 갱신.
- [ ] `git commit --signoff` (CLAUDE.md 규칙), 메시지는 영어.

## 마지막 검토

- **2026-12-23 (GA4 확인 추가):** 운영 사이트에 GA4 가 6월부터 빠져 있었는데 어떤 검사도 알려 주지 않았다. 이제 GA4 가 없는 페이지가 있으면 테스트와 운영 배포가 실패한다.
- **2026-12-23 (아키텍처 점검 전체 확인):** 점검에서 나온 수정을 모두 넣은 상태로 `go test ./...`(`-race` 포함)·JS 테스트·Lighthouse·조사 리더의 Chrome 통합 검사를 통과했고, 패키징한 앱의 서버로 에디터 화면 시나리오 16개를 확인했다. AI 는 실제 llm-gateway 로 프롬프트 실행·대본 분석·모델 목록·추가 조사를 한 번씩 돌렸다. 빌드한 피드는 운영 피드와 생성 시각만 다르다.
- **2026-12-23 (버전 갱신):** CI 의 Go 는 `go.mod` 를 따르고 Node 는 두 잡 모두 26 이다. Lighthouse 는 Node 26 에서 세 페이지 모두 접근성·SEO·모범 사례 100 으로 통과했다. 그동안 CI 가 올리지 못하던 Lighthouse 보고서(`lighthouse-report`)는 숨김 폴더 옵션을 켜서 고쳤다. **Electron 의 주 버전을 올리면** 창 닫기·종료·새로 고침·폴더 변경을 실제 창에서 확인한다(TESTS.md "미검증 영역").
- **2026-12-23 (피드 테스트 분리):** 피드 골든을 고정 예제의 형식 검사로 바꾸고, 실제 회차는 발행된 회차의 guid/enclosure/pubDate 만 기록(`published-items.tsv`)과 대조한다. **새 에피소드를 올릴 때 골든을 갱신하던 절차는 없어졌다**(아래 2026-08-08 항목은 이력이다).
- **2026-12-23 (에디터 저장 유실·출처 검사):** 에디터 화면의 규칙을 `jstest` 로 검증하고 CI 에 JS 테스트를 넣었다. 에디터 화면이나 `desktop/main.js` 의 닫기 처리를 바꾸면 TESTS.md "미검증 영역" 의 방법으로 저장소 사본에서 확인한다.
- **2026-11-29 (llm-gateway 전환):** 에디터 Assist·대본 분석·조사 리더의 AI 호출을 llm-gateway 로 옮겼다. 앱에 모델 목록이 없으므로 **CLI 업그레이드 때 카탈로그를 갱신하던 절차는 없어졌다**(아래 2026-09~10 항목은 이력이다). 대신 게이트웨이 호출 계약(요청 필드·오류 처리)을 바꾸면 실행 중인 게이트웨이로 짧게 확인한다: `GET /_write/api/assist/models`, `POST /_write/api/assist/run` 을 등급 하나와 제공자별 직접 선택 하나로, 대본 분석 하나, 조사 리더는 보고서 사본에서 한 건. 단위 테스트는 가짜 게이트웨이(`internal/llmgateway/gatewaytest`)만 쓰고, `newTestServer` 는 아무도 듣지 않는 소켓을 써서 실제 게이트웨이에 닿지 않는다. `internal/llmgateway` 는 게이트웨이 USAGE.md 의 복사본이라 고치지 않고, 안내가 바뀌면 다시 복사한다.
- **2026-10-29 (조사 리더):** 리더의 기본 모델을 GPT-6 Sol 에서 GPT-6.1 Sol 로 교체했다(codex 0.160.0, Assist 카탈로그는 그대로). 리더 절의 "조사 모델 목록 변경 시" 항목대로 확인했다. **새 세대는 CLI 기본 깊이가 달라질 수 있다** — GPT-6.1 Sol 은 low, GPT-6 Sol 은 medium 이다. 리더의 깊이 목록(medium 부터)은 큐레이션 결정이라 그대로 두고, 문서의 깊이 안내가 새 모델에도 맞는지 확인한다. 9/30 에 따로 했던 저장값 복원 확인을 그 항목에 넣었다.
- **2026-10-13:** Assist 카탈로그를 claude 2.1.296·codex 0.160.0 기준으로 갱신했다(Haiku 4.5 → Haiku 5.5, GPT-6.1 Sol 추가). claude 2.1.289 는 Haiku 5.5 를 `unrecognized_model` 로 표시해 CLI 부터 올렸다(Haiku 5.5 는 2.1.293 이상). codex 0.160.0 은 GPT-6.1 Sol 을 그대로 돌려서 올리지 않았다 — **설치된 CLI 가 새 모델을 돌리면 업그레이드는 필수가 아니다.** 10개 모델 모두 `POST /_write/api/assist/run` 으로 짧게 호출해 확인했다. 카탈로그에 effort 를 안 받는 모델이 없어졌으므로 사이드바의 "노브 숨김"은 실행 중인 앱으로 확인할 수 없고, 서버 쪽 거부만 단위 테스트(가상 목록)가 지킨다.
- **2026-09-30 (Assist 사용 크레딧 가드):** Assist 카탈로그에서 Fable 5.1 을 빼고, claude 는 모델을 반드시 명시하게 했다(빈 모델 → 400). 카탈로그를 갱신할 때 확인할 것이 하나 늘었다: **CLI `/model` 피커가 "Requires usage credits" 로 표시하는 모델은 넣지 않는다** — `-p` 실행은 동의 창 없이 사용 크레딧으로 청구하고 이를 끄는 설정이 없다. `go test ./...` 의 `TestCatalogLeavesOutFable` 이 Fable 의 재유입을, `TestOnlyClaudeRequiresAModel` 이 claude 의 모델 명시를 지킨다. 실제 호출 확인에 쓰는 claude 요청도 이제 모델을 명시해야 한다(빈 모델은 400).
- **2026-09-30 (조사 리더):** 리더의 큐레이션 목록을 같은 CLI 기준(GPT-6 Sol·Astra, Sonnet 5.5·Opus 5.5)으로 갱신하고, 서버 검증이 `research.go`의 목록을 재사용하도록 모았다. 리더 절에 "조사 모델 목록 변경 시" 항목을 추가했다.
- **2026-09-30:** Assist 카탈로그를 claude 2.1.284·codex 0.159.0 기준으로 갱신했다. **새 모델은 설치된 CLI 가 알아야 돈다** — codex 0.146.0 은 GPT-6 를 서버에서 거절당했고 claude 2.1.278 은 Opus 5.5 를 `unrecognized_model` 로 표시했다. 그래서 카탈로그 갱신은 **CLI 업그레이드 → 카탈로그 → 모델마다 `POST /_write/api/assist/run` 으로 짧게 호출** 순서다. 호출은 "모델이 돈다"만 보여 준다: CLI 는 모델이 못 받는 effort 를 오류 없이 실행하므로(GPT-6 Luna 에 ultra) 모델별 effort 상한은 CLI 모델 레지스트리와 codex 계정 카탈로그로 확인한다. claude 호출은 CLI 로그인(`claude auth status` 의 `loggedIn`)이 살아 있어야 한다.
- **2026-09-20:** Assist 사이드바의 모델/effort 어휘를 `internal/editor/assist/catalog.go` 한 곳으로 모았다. **CLI(claude·codex)를 업그레이드하면 이 카탈로그를 다시 확인한다** — CLI 는 기계가 읽을 모델 목록을 내주지 않아 수기 목록이고, 계정에 있는 모델이라도 설치된 CLI 버전이 못 쓰는 경우가 있다(오늘 GPT-6 Astra 가 그래서 빠져 있다). 확인 방법: 카탈로그의 모델 하나씩 `POST /_write/api/assist/run` 으로 짧게 호출. 에디터 UI 는 `cmd/build` 산출물이 아니므로 사이트 게이트에는 영향이 없다.
- **2026-08-08:** 아이템 `<description>` 을 HTML 로 발행하도록 변경하며 피드 골든을 갱신. 골든은 이제 "`gen-rss.js` 바이트 패리티"가 아니라 **구독자 계약(guid/enclosure/pubDate) + 현재 피드 형태**의 회귀 가드다 — 의도된 피드 변경 시 갱신 후 `git diff` 로 계약 필드 불변을 확인한다.
- **2026-08-01:** 팟캐스트 챕터 도입 — 정적 산출물 항목에 조건부 `episodes/<id>.chapters.json` 추가. 피드 골든은 챕터 미선언 시 그대로 유효(네임스페이스 조건부 선언).
- **2026-06-16:** 접근성/성능을 CI에서 검증하도록 추가 — `go test` 의 마크업 불변식(`a11y_perf_test.go`) + 새 `lighthouse` 잡(Lighthouse CI, a11y/SEO/BP=100 하드 게이트). 로컬 재현: `npx @lhci/cli@0.14.x autorun`.
- **2026-06-16:** Go 정적 생성기로 마이그레이션(Next/Nextra 제거). 검증 기준을 `go build`·`go vet`·`go test`·`go run ./cmd/build` 로 교체. CI 를 Go 로 전환.
- (이전) 2026-06-15: Next 기반 — RSS 포맷 스냅샷 + 데이터 유효성 테스트, GitHub Actions CI 도입.

## 로컬 조사 리더 변경 시 (2026-09-16)

- 필수: `go build ./...`, `go vet ./...`, `go test ./...`, 조사/CLI 패키지 race 검사, 공개 사이트 빌드와 RSS·정적 산출물 확인.
- UI 변경 시: [TESTS.md](TESTS.md)의 Chrome 통합 검사와 desktop/mobile 화면 확인. 원문 문단 수·내용, 삽입 위치·스크롤 유지, 저장 후 재열기, 스킬 임시 사본 반영, 오프라인·인쇄를 확인한다. 파일 URL에서의 전송·CORS와 연결 중단/복구 시 새 창 이동 없이 초안이 보존되는지도 확인한다.
- 게이트웨이 호출 계약 변경 시(2026-11-29부터, 이전의 "CLI 호출 계약"): 실행 중인 llm-gateway 로 보고서 사본에서 실제 조사가 완료·저장되는지 확인한다. 로그인되지 않은 제공자는 게이트웨이의 `auth_required` 안내가 보이는지로 갈음하고 그 한계를 기록한다. 끝나면 설치된 `.local-bin/retrotech-research`를 다시 빌드한다.
- 모델 목록은 게이트웨이가 정한다. 리더에 목록이 없으므로 2026-09-30 의 "조사 모델 목록 변경 시" 절차는 없어졌다. 메뉴(등급·직접 선택) 동작을 바꾸면 Chrome 통합 검사를 다시 실행한다.
- 이 리더의 HTML/JS는 공개 사이트 `cmd/build`에 포함되지 않는다. 공개 사이트 코드·콘텐츠·자산에 변경이 없으면 사이트 수동 렌더와 Lighthouse 재측정은 요구하지 않고 기존 사이트 불변식·빌드로 회귀를 확인한다. 공개 사이트 변경이 함께 있으면 위 사이트 게이트를 그대로 적용한다.
