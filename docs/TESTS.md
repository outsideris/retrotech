# Tests — RetroTech

## 실행

```bash
go test ./...            # 전체
go test ./internal/...   # 패키지별
go test ./internal/builder -run 'Golden|Contract' -v        # 피드 형식 + 발행된 회차의 계약
go test ./internal/builder -run 'Golden|Contract' -update   # 형식 변경 수락 + 새 회차를 계약에 기록
node --test internal/editor/jstest/*.test.mjs   # 에디터 화면의 규칙(편집 상태·초안 채우기)
cd desktop && npm test   # 데스크톱 앱(Electron 메인 프로세스) JS 테스트
```

- 러너: Go 표준 `testing`. 외부 테스트 의존성 없음. 에디터·데스크톱 JS 는 Node 내장 `node --test`(추가 의존성 없음).
- **CI:** GitHub Actions(`.github/workflows/ci.yml`)가 push(main)/PR 마다 `go vet`·`go test`·`go run ./cmd/build` 와 위 JS 테스트를 실행해 피드 회귀와 빌드 깨짐을 자동 검증한다.

## 현황

| 테스트 파일 | 대상 | 검증 범위 |
| --- | --- | --- |
| `internal/parser/parser_test.go` | `parser` | 프론트매터/본문 분리, 폴드(`>`)·따옴표 title 의 trailing newline 보존(피드 패리티 핵심), 블록 스칼라 description, 로드·날짜 내림차순 정렬·`index.*` 제외, **`chapters:` 파싱·`StartSeconds`("MM:SS"/"HH:MM:SS"/60분 초과/유효성)·불량 챕터 로드 거부**(빈 title·잘못된 start → `LoadEpisode` 에러), **날짜 검사**(없음·`2026/13/45`·`2026-09-20` → 파일 이름이 든 오류, 0 미패딩·따옴표는 허용) |
| `internal/builder/feed_test.go` | `feed.go` | **피드 형식 골든**(`TestBuildFeedMatchesGolden`): 고정 예제 `testdata/episodes/*.md` 를 디렉터리째 읽어 만든 피드가 `testdata/feed.golden.xml` 과 바이트 동일(폴드·평문 제목, 0 미패딩 날짜, description2, 저장된 `feedDescription`, 챕터, 같은 날 두 회차의 순서). **발행된 회차의 계약**(`TestPublishedItemsKeepTheirContract`): 실제 `content/episodes` 로 만든 피드에서 `testdata/published-items.tsv` 에 기록된 회차가 모두 있고 guid·pubDate·enclosure(URL·크기)가 그대로인지. 기록에 없는 새 회차와 제목·설명·챕터 수정은 통과한다. **챕터**: 챕터 선언 시 `xmlns:podcast` + `<podcast:chapters>` + description 타임스탬프 줄 병기, 미선언 시 피드 무변화(네임스페이스·태그 부재). **description HTML**(`DescriptionHTML`): 줄바꿈→`<br/>`·빈 줄→`<p>`·연속 빈 줄 병합·앞뒤 개행 제거·맨 URL→`<a href>`·문장부호는 앵커 밖·`&`/`<`/`>` 이스케이프(URL 쿼리 `&` 포함)·빈 입력→빈 결과, 아이템 description 이 CDATA 안에서 이스케이프되지 않은 HTML 로 나가는지, **저장된 `feedDescription`** 이 있으면 그대로 실리고 평문 description 은 무시되는지, 저장된 HTML 뒤에도 챕터 문단이 덧붙는지 |
| `internal/builder/chapters_test.go` | `chapters.go` | Podcasting 2.0 chapters JSON 생성(버전 "1.2.0", `startTime` 초 변환, title trim), 챕터 없는 에피소드는 nil, 잘못된 start 에러, `ChaptersRelPath` 경로 |
| `internal/builder/badges_test.go` | `badges.go` | 항상 노출되는 Apple/YouTube/Spotify/RSS, 회차 딥링크 사용·`&`→`&amp;` href 이스케이프, 배지별 예약 높이(`height` SVG 비율, `height="0"` 부재 → CLS 방지) |
| `internal/builder/render_test.go` | `render.go` | 홈·episodes 페이지 내비 링크(상호 연결), 에피소드 title·`<!--badges-->` 치환·footer, `## 레퍼런스:` 리스트의 `.refs` 자동 래핑, 한 개의 `role="main"` 랜드마크·skip 링크, **title 규칙**(`<title>`=맨이름·og:title=접미사, 전 페이지 타입), **페이지 설명**(회차는 자기 요약을 한 줄로·이스케이프, 요약이 없는 회차와 홈·목록·404 는 쇼 소개) |
| `internal/builder/sitemap_test.go` | `sitemap.go` | sitemap.xml 구조(urlset/xmlns)·홈/episodes/에피소드 URL 포함·404 제외·랜딩 `lastmod`=최신 에피소드 날짜·유효 XML |
| `internal/builder/a11y_perf_test.go` | `render.go`·`badges.go`·`render_layout.go` (전 페이지 타입) | **접근성/성능 불변식**(브라우저 없이 `go test`로): 제목 계층 건너뜀 없음·단일 h1, 모든 `img` `alt`, 단일 `role="main"`+skip 링크, 다크 토글 키보드 조작(role/tabindex/Enter·Space), `html lang`·`title`, iframe `loading="lazy"`·`title`, `height="0"` 부재(CLS), 커버 preload는 home·404 한정·`fetchpriority`, 커버 `width/height` |
| `internal/editor/compose_test.go` | `compose.go`·`form.go` | **에디터 라운드트립 안전망**: `content/episodes/` 전체 회차를 폼으로 변환→재합성→재파싱해 ① 프론트매터 값 동일(`reflect.DeepEqual`) ② 구조화 본문 바이트 동일 ③ 재합성 에피소드의 `BuildFeed` 가 원본과 **바이트 동일**(피드 골든 계약 보호). 추가: 블록 스칼라 chomping(strip/clip/keep) 값 보존, `parseLinkItem` 가역성(괄호 포함 URL·plain 텍스트), 빈 섹션 생략(레퍼런스 없는 회차), **챕터 라운드트립**(`TestChaptersSurviveFrontmatterRoundTrip`): 합성한 `chapters:` 가 값 동일하게 재파싱되는지 — bare `"02:41"` 의 sexagesimal 해석(→161) 방지용 강제 따옴표, 비ASCII 시작·`": "`·`#`·따옴표 포함 제목, `HH:MM:SS`, 예약어(`true`) 제목, `StartSeconds()` 초 변환. 챕터 없는 회차가 빈 `chapters:` 키를 얻지 않는지(`TestComposeOmitsChaptersWhenEmpty`) |
| `internal/editor/derive_test.go` | `derive.go` | `deriveDescription`: 마크다운 링크/이미지 → 텍스트 축약(괄호 포함 URL), 다문단·trailing newline 규약(1개), 빈/공백 입력 → 빈 값, 멱등성(재파생 무변화). **`deriveFeedDescription`**: description+description2 → 피드 HTML(줄바꿈 `<br/>`·description2 별도 `<p>`·description2 내부 빈 줄 분리·description2 없음·빈/공백 입력 → 빈 값, trailing newline 1개) |
| `internal/editor/store_test.go` | `store.go` | 에피소드 파일 CRUD(생성/조회/수정/삭제/목록), 중복 생성 거부(`ErrExists`)·미존재(`ErrNotFound`), 슬러그 검증(`ValidID`)·unsafe id(path traversal) 거부(`ErrInvalidID`), 수정이 path id 기준(본문 id 무시 → URL/guid 불변), **description 파생**(Create 가 클라이언트 값 무시·intro 에서 링크 제거, Update 는 intro 미변경 시 레거시 description 바이트 보존·변경 시 재파생), **`feedDescription` 저장**(Create 가 파일에 블록 스칼라로 기록·무관한 수정은 보존·intro 변경 시 재생성, 필드 없는 레거시 파일은 무관한 수정으로 필드가 생기지 않음), 형식이 깨져 읽을 수 없는 파일은 저장이 덮어쓰지 않음 |
| `internal/editor/editor_test.go` | `editor.go` | HTTP 핸들러 전수(httptest): 목록·조회(필드 보존)·수정(200)·삭제(204)·재조회(404), 에러 코드(미존재 404·잘못된 슬러그 400·깨진 JSON 400), `POST /preview`(text/html·제목·레퍼런스 링크 렌더), UI/자산 서빙(임베드 index·app.js + `Cache-Control: no-store`, `public/` styles.css, `/`→302), `New` 가 content/episodes 없는 repo 거부, **초안 API 라이프사이클**(create→list→save→get→publish→episode 200·draft 404, 이미 있는 id 로 발행하면 409 이고 초안과 회차가 그대로, id 없는 발행 400), **초안 find-or-create**(`POST /drafts` body `{id}` — 동일 id 초안 존재 시 200 재사용·미존재 시 201 생성, 초안 개수 불변), **HTTP description 파생**(PUT 응답이 파생 값 반영, intro 미변경 + 낡은 클라이언트 description 이 저장값을 오염시키지 않음), **챕터 보존**(`TestSaveWithoutChaptersKeepsThem`: UI 가 보내는 모양 — `chapters` 키 없음 — 으로 에피소드와 초안을 저장해도 챕터가 남고, 빈 목록을 명시하면 지워짐), **Assist ↔ llm-gateway**(가짜 게이트웨이 `gatewaytest` 소켓): `GET /assist/models` 가 게이트웨이 목록을 선택지로 내보냄(기본 등급·등급 4개·모델의 provider/계열/effort), **게이트웨이가 꺼져 있으면** models·run·analyze 모두 503 + "llm-gateway가 실행 중이 아닙니다"·`llm-gateway check` 안내, run 이 `{tier}` 와 `{provider,model,effort}` 를 그대로 넘김(`app: retrotech`, `feature: run`, `timeoutSec` 180, Fable 도 그대로), analyze 는 `feature: analyze`·600, 게이트웨이 오류의 상태·메시지·hint 전달(400 `model_unavailable`), **모양이 틀린 요청은 게이트웨이에 닿지 않음**(빈 프롬프트·대본, 등급도 모델도 없음, 등급+모델, 등급+effort, 등급+provider → 400 이고 게이트웨이 요청 0건), **사이드바 id 계약**(`assist-tier`·`-tier-hint`·`-tuning`·`-model`·`-effort`·`-effort-knob` 이 `index.html` 과 `app.js` 양쪽에 있고, `assist-providers` 버튼은 없다). `newTestServer` 는 아무도 듣지 않는 소켓을 쓰므로 어떤 테스트도 실제 게이트웨이에 닿지 않는다, **`TestRefusesOtherWebsites`**(다른 사이트·샌드박스 페이지·다른 로컬 서버의 쓰기와 127.0.0.1 로 돌린 도메인의 읽기·쓰기는 403 이고 초안이 생기지 않음, 에디터 페이지·`localhost`·`curl` 은 통과), `.mjs` 자산이 JavaScript 로 나가는지 |
| `internal/editor/jstest/edit-session.test.mjs` | `assets/edit-session.mjs` | **편집 상태**(가짜 폼·저장, 가짜 시계): 입력이 멈추면 자동 저장, 자동 저장 전에 옮기면 먼저 저장, 저장 중에 친 글도 저장, 저장 실패 시 묻기·재시도, 발행된 회차는 스스로 저장하지 않고 묻기, 되돌린 변경은 묻지 않기, 저장 버튼 뒤에 친 글은 미저장, 다음 항목에 이전 초안의 저장이 가지 않기, 닫힌 항목은 저장하지 않기 |
| `internal/editor/jstest/draft-form.test.mjs` | `assets/draft-form.mjs` | 음악 표기 → description2·배경음악 구성과 되읽기, id → 오디오 주소(직접 넣은 주소 유지), 분석 결과로 초안 채우기, 다시 가져올 때 작성자가 넣은 값 유지, 초안 생성 실패 시 오류를 내고 아무것도 쓰지 않기 |
| `internal/editor/drafts_test.go` | `drafts.go`·`compose.go` | 초안 스토어: 생성(빈 폼·결정적 slug)·조회·저장(자동저장, 미존재 ErrNotFound, **구조화 초안의 description 을 intro 에서 파생**)·**`FindByEpisodeID`**(동일 id 초안 검색·빈/미존재 id 미매치)·목록(빈 디렉터리=빈 목록)·삭제, slug 동초 충돌 `-2` 접미사, 수정시각 내림차순 정렬, **발행**(episode 기록·**발행 날짜 스탬프**·초안 삭제·필드 보존·description 파생)·잘못된(빈)/중복 id 거부(초안 생존), 거의-빈 폼의 `ComposeFile` 가 유효·재파싱 가능 |
| `internal/editor/audio_test.go` | `audio.go` | **mp3 R2 업로드·enclosure 검증**: `POST /audio/upload`(fake 업로더 주입 — 키·바이트 전달 검증, 공개 URL 응답, 잘못된 키(traversal·비 mp3·공백)/파일 누락/빈 파일 400, 업로더 실패 502+원인), `wranglerPutArgs`(bucket/key/`--remote`/content-type 플래그), `POST /audio/check`(httptest 대상 서버 — Range 206 크기 일치 OK, 크기 미지정 OK, **크기 불일치 실패**, 404 실패, 연결 불가 실패(200+결과, 500 아님), 비 http(s) URL 400, Range 미지원 200 서버도 크기 검증). (실제 wrangler exec 는 환경 의존이라 미검증 — 수동 E2E 로 확인) |
| `internal/editor/assist/assist_test.go` | `assist.go`·`analyze.go`·`research.go` | **llm-gateway 요청**(가짜 게이트웨이 소켓, 실제 클라이언트 사용): `Choice.Validate`(등급만·모델만·모델+provider+effort 허용, 빈 선택·모델 없는 effort/provider·등급+모델/effort/provider 거부), Run 이 보내는 본문(`app`·`feature`·등급 또는 계열·effort·`timeoutSec`)과 응답의 실제 provider/model/effort/tier·시간·토큰을 `Meta` 로, 모양이 틀린 선택은 보내지 않음, 빈 답 거부, **오류 문구**(게이트웨이 `message — hint`, 429 상태 유지, 꺼진 게이트웨이는 503 + `llm-gateway check`, 앱 시간 초과 504, 기타 502), 호출자 취소가 대기를 끝냄, `RunResearch` 가 `web: search`·스키마·900초를 붙이고 `json` 이 없으면 거부, `AnalyzeScript` 가 `feature: analyze`·600초로 보내고 제목·참고 링크를 정리 |
| `internal/editor/assist/catalog_test.go` | `catalog.go` | **게이트웨이 목록 → 선택지**: `visible`·`allowed` 인 모델만(숨긴 Opus 5·차단된 Luna 제외, **Fable 포함**), 값은 계열 이름이고 같은 계열이 둘이면 뒤의 것은 ID, 모델별 effort·새 모델 표시, 등급 순서·라벨·이 Mac 의 후보(목록에 없는 후보 제외, 한도 중인 후보는 풀리는 시각), 제공자 오류(`problems`), 빈 목록이 `[]` 로 직렬화, 꺼진 게이트웨이 안내 |
| `internal/editor/assist/analyze_test.go` | `analyze.go` | 대본 분석: **`TestAnalyzeScript`**(가짜 게이트웨이와 로컬 페이지로 처음부터 끝까지 — 요청의 기능 이름·제한 시간·등급·`schema`(네 항목 모두 필수, 그 외 금지)·페이지 제목이 붙은 링크 목록, 응답의 `json` 사용·공백과 "Episode" 라벨 정리·지어낸 링크 폐기), 결과가 없거나 비면 오류, **`normalizeScriptTitle`**(제목 앞 "Episode" 라벨 제거 — 대소문자·구분자(`:`/`-`) 동반 제거, "Episodes…"·중간의 "Episode"·라벨뿐인 제목·빈 문자열은 불변), **`reconcileRefs`**(추출 링크 전부·문서 순서 보장, 모델 누락 → 앵커/URL 폴백, 목록 밖 URL 폐기), **`analyzePrompt`**(모든 추출 URL·페이지 제목·제목 규칙 포함, 링크 없으면 빈 배열 요청) |
| `internal/editor/assist/titles_test.go` | `titles.go` | 링크 페이지의 `<title>` 읽기(로컬 서버): 엔티티·줄바꿈·NBSP 정리, 리다이렉트, 제목 없음·빈 제목·404·EUC-KR·1MiB 뒤의 제목·연결 거부·잘못된 URL 은 제외, 300자 제한, User-Agent, 응답 없는 사이트가 있어도 나머지는 제때 오고 동시에 8개까지만 읽기 |
| `internal/editor/assist/links_test.go` | `links.go` | `ExtractLinks`: 마크다운 링크+맨 URL 혼합 문서 순서, URL 중복 제거(첫 등장 우선), 이미지(`![]()`) 제외, 괄호 포함 URL(Wikipedia), 문장부호 트림, 링크 없는 대본 → 빈 목록, **`utm_source=chatgpt.com` 제거**(단독/앞/뒤 파라미터·프래그먼트 유지·다른 utm 보존·클린 URL 과 변형 dedupe) |
| `cmd/build/deploy_test.go` | `scripts/cf-build.sh`·`cmd/build` | **배포 스크립트**(Cloudflare 와 같은 명령을 사이트 사본에서 실행. `go test` 는 통과한 것으로 두고, 빌드는 실제 `cmd/build`, 알림은 로컬 서버로 받음): 운영은 모든 페이지에 GA4 가 한 번씩, 한 페이지라도 빠지면 배포 거부·로그에 페이지 이름·실패 알림, 프리뷰·로컬은 분석 코드 없음, 환경에 있던 `ANALYTICS_ID` 는 무시 |
| `cmd/app/shellpath_test.go` | `shellpath.go` | `injectLoginPath`: 로그인 셸 PATH 채택(셸 exec 스텁), 실패 시 기존 PATH 보존(이제 wrangler 용) |
| `internal/llmgateway/gatewaytest` | (테스트 도우미) | 유닉스 소켓의 가짜 llm-gateway: 2026-11-29 실제 응답 모양의 `/v1/models`, `/v1/run` 은 모르는 필드를 거부하고 요청을 기록, 답은 테스트가 정한다. macOS 소켓 경로 104바이트 제한 때문에 `/tmp/lgw-*` 를 쓴다. `Off` 는 아무도 듣지 않는 소켓 |
| `desktop/restart-policy.test.js` | `desktop/restart-policy.js` | 사이드카 자동 재시작의 크래시 루프 가드(순수 모듈·클록 주입): 안정 사망은 항상 재시작, 연속 quick failure 3회 초과 시 포기, 안정 구동(≥10s) 시 카운터 리셋, spawn 즉시 실패도 계수(무한 재시작 방지). 실행: `cd desktop && npm test` |

- **피드 테스트는 두 가지를 따로 지킨다**(2026-12-23). 형식은 고정 예제로, 구독자 계약(guid/enclosure/pubDate)은 실제 회차로 본다. 그 전에는 골든이 실제 회차 전부의 피드였다. 그래서 새 회차를 올리거나 제목을 고칠 때마다 골든을 함께 갱신하지 않으면 CI 와 Cloudflare 배포가 막혔다(2h, 2i).
- **새 에피소드를 올릴 때 테스트 쪽에서 할 일은 없다.** 다만 새 회차는 `published-items.tsv` 에 기록돼야 이후의 실수(파일 이름·오디오·날짜 변경)를 막는다. 위 `-update` 명령이 새 회차만 끝에 덧붙인다. 테스트를 `-v` 로 실행하면 아직 기록되지 않은 회차를 알려 준다.
- **발행된 회차의 계약을 일부러 바꿀 때**(예: mp3 를 다시 올려 크기가 달라짐)는 `published-items.tsv` 의 그 줄을 손으로 고친다. `-update` 는 이미 기록된 줄을 고치지 않는다.
- **피드 형식을 일부러 바꿀 때**는 `-update` 로 골든을 다시 만들고 `git diff` 로 바뀐 곳을 확인한다. 형식의 기준은 마이그레이션 전 `gen-rss.js` 출력(pubDate 09:00 UTC)이고, 아이템 `<description>` 만 2026-08-08 에 HTML 로 바꿨다.
- 외부 의존성(goldmark·yaml) 자체는 테스트하지 않고, 우리 코드의 입출력·계약만 검증한다(CLAUDE.md 규칙).

## 접근성/성능 검증 (2층)

`go test` 의 단위 테스트 외에, 접근성·성능은 두 층으로 CI에서 검증한다([PERFORMANCE.md](./PERFORMANCE.md) 참고).

1. **Go 마크업 불변식**(`a11y_perf_test.go`) — 위 표 참고. 무의존성·결정적, 기존 `test` 잡에 포함.
2. **Lighthouse CI**(`.lighthouserc.json`, `lighthouse` 잡) — 실제 브라우저 감사. 접근성/SEO/Best-Practices=100 하드 게이트. 로컬 실행: `npx @lhci/cli@0.14.x autorun`(`cmd/serve` 를 자동 기동, Node+Chrome 필요).

## 미검증 영역

- 페이지 HTML 의 시각 렌더는 **스크린샷 비교**(참고 빌드 `_ref_dist` 대비)로 수동 검증했다. 자동 스냅샷은 없음.
- `cmd/build` 의 파일 쓰기·정적 복사·CSS 핑거프린트 경로 자체(빌드 성공과 배포 스크립트 테스트로 간접 확인).
- 운영 호스트 동작(압축/캐시/HTTPS) — 별도 확인.
- **에디터 화면과 앱 창의 연결**(`app.js` 의 `openItem`·`publishDraft`·`importScript`, `desktop/main.js` 의 `will-prevent-unload`): 규칙은 위 `jstest` 가 검증하지만 화면에 붙은 부분은 자동 테스트가 없다. 바꾸면 저장소 사본으로 직접 확인한다. 2026-12-23 에는 Chrome 으로 16가지(옮기기·저장 실패·발행·가져오기·업로드 중 이동·새로 고침·다른 사이트의 요청)를 고치기 전후 빌드에서 비교했고, Electron 45 로 창 닫기·종료·새로 고침·폴더 변경의 두 답을 확인했다. `/audio/upload` 는 실제 R2 에 올리므로 확인할 때 반드시 가로챈다.
- **Assist 사이드바 JS**(`app.js` 의 `loadAssistModels`/`renderEfforts`/`showAssistPick`/`fillSelect`): 모듈로 분리되어 있지 않아 단위 테스트가 없다. 실행 중인 앱을 브라우저로 직접 확인한다(2026-11-29: 기본 `Standard · Opus 5.5 high` 와 후보 줄, 직접 선택의 모델·effort, 모델을 바꾸면 그 모델의 effort 만, 저장값 복원, 게이트웨이가 꺼졌을 때의 안내, 콘솔 오류 없음. 같은 날 목록 자동 갱신: 파일에서 목록을 읽는 가짜 게이트웨이에 에디터와 조사 리더를 붙이고, 열어 둔 채 목록을 Opus 5.6 이 들어온 것으로 바꾼 뒤 `focus` 를 보내면 두 메뉴가 `Standard · Opus 5.6 high`·`Claude · Opus 5.6 · 새 모델` 로 바뀌고 직접 선택(`claude:opus`/xhigh)은 그대로다. 30초 안의 `focus` 는 다시 받지 않는다). Go 쪽은 DOM id 계약만 지킨다. 2026-11-28 이전의 카탈로그·CLI 확인 기록은 git 이력에 있다.
- **실제 게이트웨이 호출:** 단위 테스트는 가짜 게이트웨이만 쓴다(구독 사용량을 쓰고 답이 매번 달라서). 게이트웨이를 거친 실제 실행은 실행 중인 앱의 `POST /_write/api/assist/run`·`analyze` 와 조사 리더로 짧게 확인한다. 모델 목록·effort 상한·격리의 정확성은 llm-gateway 의 책임이고 그 저장소에서 검증한다.

## 후보 (향후)

- `render.go` 의 프로즈 후처리(외부 링크·heading anchor·badges 마커 치환) 단위 테스트.
- 페이지 생성 골든(주요 페이지 HTML 스냅샷) — 단, 의도적 마크업 변경 시 갱신 부담 고려.

## 로컬 조사 리더 (2026-09-16)

- `internal/research/research_test.go`: 문단 위치별 HTML/Markdown 삽입, 원문 보존, 정정·이스케이프, 숨김/복원/재시작, 외부 변경 충돌, 상태 저장 실패의 출력 복구, 결과 스키마·출처 검증, HTTP Host/Origin/경로 제한, 비동기 완료·취소·동시 요청 제한, 명시적 스킬 반영·중복 방지. **모델 선택**(`TestModelChoiceReachesTheRunner`, 2026-11-29): 등급이나 모델·effort 가 그대로 실행기에 가고, 모양이 틀린 선택(등급+모델, 등급+effort, 모델 없는 provider·effort, 빈 선택)은 400 이다. 저장되는 추가 조사는 **실제로 답한 모델·effort** 를 HTML 과 Markdown 에 남긴다. `TestModelsEndpoint`: `GET /api/models` 가 목록을, 게이트웨이가 꺼져 있으면 503 과 안내를 준다. `TestGatewayRunner`: 기본 실행기가 가짜 게이트웨이에 `feature: research`·`web: search`·결과 스키마·900초·등급을 보내고 JSON 결과와 답한 모델을 받으며, 게이트웨이 오류는 `message — hint` 로 실패 사유가 된다. **게이트웨이 이전 기록**(`TestPreGatewayHistoryStaysUsable`): `gpt-6-sol` 로 저장된 완료 조사가 재시작 후에도 그 모델명으로 렌더되고, 그 조사의 후속 질문을 등급으로 받는다. `TestPanelMenuIdsAreWiredUp`: 메뉴 id 가 `panel.html` 과 `workbench.js` 양쪽에 있고 정적 모델 목록이 돌아오지 않는다. **스킬 없음**(`TestMissingSkillStopsTheReader`, 2026-10-31): 스킬 폴더가 없거나, 링크가 끊겼거나, 폴더에 `SKILL.md`가 없거나, `SKILL.md`가 폴더이면 `NewStore`가 `ErrSkillMissing`과 그 경로로 멈추고, 스킬 폴더를 가리키는 링크는 받는다. 확인을 끄는 변이와 일반 파일 확인만 끄는 변이를 모두 잡는다.
- `internal/research/browser_test.go` + `scripts/test-research-browser.mjs`: 선택 실행하는 Chrome 통합 검사. 실제 arch/Bazaar 보고서의 사본을 사용하고, 조사 결과만 결정적인 fixture로 주입한다. 기존 119개 문단 보존, 위치 선택·전송·읽던 위치 유지·정정, 답변에서 고른 글자와 키보드 초점이 4초마다의 상태 확인 뒤에도 남는지, 숨김/복원/새로고침, 임시 스킬 반영, 오프라인·인쇄·390/320px를 검증한다.

```sh
go test -race ./internal/research ./internal/editor/...
RETROTECH_BROWSER_QA_NODE=/absolute/path/to/node \
RETROTECH_BROWSER_QA_REPORT=/absolute/path/to/pristine-report \
PLAYWRIGHT_MODULE=/absolute/path/to/playwright/index.mjs \
go test ./internal/research -run TestBrowserWorkflow -v -count=1
```

Chrome가 필요하며 Node/Playwright는 검증 전용이다. 브라우저 검증 설정이 없는 기본 Go 실행에서는 이 선택 검사만 건너뛴다. 2026-09-16 로컬에서 전체 브라우저 검사와 실제 Codex Sol/high 호출을 별도로 실행했다. Claude는 로컬 로그인이 없어 실제 모델 호출은 미검증이며 fake CLI의 구조화 출력·오류 처리를 확인했다. 강제 전원 종료와 클라우드 서비스 가용성은 자동 테스트 범위 밖이다.

### 파일 HTML 연결 회귀 (2026-09-24)

- `TestFileOriginConnection`: `Origin: null`의 토큰 없는 읽기·잘못된 토큰·외부 웹 출처 거부, API preflight, 올바른 토큰의 읽기/쓰기, 재시작 후 연결 토큰 보존 및 다른 보고서와의 분리.
- `cmd/research/main_test.go`: 실행기가 경로를 인용하는 계약. `-skill` 기본값이 Codex 사용자 스킬 링크(`~/.agents/skills/research-retrotech`)인지(2026-10-31).
- Chrome 통합 검사는 이제 주 흐름을 `file://…/index.html`에서 시작한다.

### 조사 모델 갱신 (2026-09-30)

- 단위·HTTP 테스트는 위 두 파일의 메뉴↔서버 일치, 목록 고정, 사유별 거부, exec 전 거부, 빠진 모델 기록 항목이다. 변이 6건(메뉴에만 모델 추가, 목록에만 모델 추가, `researchArgs` 검증 제거, `Start` 검증 제거, 메뉴 기본값 변경, 메뉴에 max 추가)을 모두 이 테스트들이 잡는 것을 확인했다.
- Chrome 통합 검사(`TestBrowserWorkflow`)를 다시 실행했다. 깨끗한 보고서는 설치본의 `.research/base.html`·`base.md` 사본을 쓰고 Playwright 1.59.1(`PLAYWRIGHT_MODULE`)을 지정했다. 119문단 보존과 기본 메뉴(GPT-6 Sol/high)로의 file:// 제출 등 12항목이 통과했다. 저장값 복원은 헤드리스 Chrome으로 따로 확인했다: 빠진 모델 → 기본 Sol, 목록에 없는 깊이 → high, 유효한 값은 유지.
- 실제 CLI: 설치본 보고서 사본 4개와 스킬 사본에 새 바이너리를 띄우고 모델마다 짧은 사실 확인 질문을 보냈다. GPT-6 Astra/medium·Sonnet 5.5/high·Opus 5.5/high는 1~2분 안에 `verified`로 끝났다. GPT-6 Sol/high는 약 4분 뒤 원문 페이지(lists.gnu.org, 응답 약 9초)를 열지 못했다고 밝히고 `partial`로 저장했다. 같은 Sol의 medium은 다른 질문에서 55초에 `verified`였다. Fable 요청은 400으로 거부됐다. 검색 결과와 소요 시간은 질문·사이트에 따라 다르므로 품질 비교로 보지 않는다. 실제 CORS를 통한 질문·삽입·스킬 반영과 새 창/URL 이동 없음, 통신 중단·복구·질문 초안 유지, 끊긴 순간 전송했을 때 오류 알림을 닫고 재시도, 완전 오프라인을 검사한다. 테스트의 모델 응답은 기존과 같이 fixture이며 실제 로컬 AI CLI 호출 계약은 이번 변경 범위 밖이다.

### 조사 기본 모델 교체 (2026-10-29)

- 단위·HTTP 테스트의 목록 핀과 메뉴 기본값을 GPT-6.1 Sol로 바꿨다. `TestRetiredModelHistoryStaysUsable`은 이번에 빠진 `gpt-6-sol` 기록으로 확인한다(설치본에 그 모델의 조사 5건이 있다). 거부 표에 이전 세대 GPT-6 Sol과 Assist 카탈로그에 새로 들어온 GPT-6.1 Terra를 더했고, CLI 기본 깊이가 low인 GPT-6.1 Sol에서도 low를 거부하는지 본다. 변이 4건(메뉴에만 옛 Sol, 목록에만 옛 Sol, 목록·메뉴 둘 다에 옛 Sol 추가, 메뉴 첫 항목을 Astra로)을 모두 테스트가 잡았다.
- Chrome 통합 검사(`TestBrowserWorkflow`)를 다시 실행했다. 깨끗한 보고서는 설치본의 `.research/base.html`·`base.md` 사본이고 Playwright 1.59.1을 지정했다. 119문단 보존과 기본 메뉴(GPT-6.1 Sol/high)로의 file:// 제출 등 12항목이 통과했다.
- 저장값 복원은 새 바이너리를 띄운 보고서 사본을 내장 브라우저로 열어 확인했다. `codex:gpt-6-sol`/xhigh를 저장해 두면 GPT-6.1 Sol/xhigh로 열리고, `codex:gpt-6-astra`/medium은 그대로 복원된다. 콘솔 오류는 없다. 같은 보고서 사본에 설치된 이전 바이너리와 새 바이너리를 띄워 메뉴 전후 스크린샷도 찍었다.
- 실제 CLI: 설치본 보고서 사본에 새 바이너리를 띄우고(codex 0.160.0) GPT-6.1 Sol로 두 번 조사했다. high는 2분 31초 뒤 `partial`로 저장됐다. 메일 발송 시각과 수신 목록은 LWN 재수록본으로 확인했지만 원래 목록의 개별 메시지 주소는 찾지 못했다고 밝혔다. medium은 45초 뒤 `verified`로 저장됐다(출처 2, 동시대 논문 포함). 두 결과 모두 HTML·Markdown에 모델명과 함께 렌더됐고, 원본 보고서의 해시는 그대로다. `~/.codex/skills/research-retrotech`가 이 Mac에 없어 스킬은 보고서 `versions/`의 9/16 SKILL.md 백업 사본을 썼다. Claude 모델은 목록이 바뀌지 않아 다시 호출하지 않았다.

### llm-gateway 전환 (2026-11-29)

- 에디터 Assist·대본 분석·조사 리더가 CLI 대신 llm-gateway 를 쓴다. 단위·HTTP 테스트는 모두 `gatewaytest` 의 가짜 게이트웨이로 바꿨다. CLI 실행·카탈로그·조사 목록 핀 테스트(`TestCatalog*`, `TestParseClaude`/`Codex`, `TestResearch*`, `TestModelMenuIsWhatTheServerAccepts`)는 그 대상이 없어져 지웠다.
- Chrome 통합 검사(`TestBrowserWorkflow`)는 가짜 모델 목록(`fakeCatalog`)으로 등급 메뉴를 채워 다시 실행했다. 깨끗한 보고서는 설치본의 `.research/base.html`·`base.md` 사본, Playwright 1.59.1. 119문단 보존과 12항목이 통과했다.
