# 에피소드 관리 데스크톱 앱 (RetroTech Editor)

> 에피소드를 마크다운 파일을 직접 편집하지 않고 폼으로 관리하는 데스크톱 앱.
> 구조·구성 요약은 [ARCHITECURE.md](../ARCHITECURE.md#에피소드-관리-데스크톱-앱-retrotech-editor),
> 도메인/UX 의도는 [DESIGN.md](../DESIGN.md#에피소드-관리-데스크톱-앱-에디터), 테스트는 [TESTS.md](../TESTS.md).
> 참고 구현: `blog.outsider.ne.kr` 의 Electron 글쓰기 도구.

## 배경 / 목표

에피소드는 `content/episodes/<id>.md` 한 파일이고, 그동안 손으로 직접 편집했다. 프론트매터 YAML 에는
손이 많이 가는 함정이 많다 — `duration: "17:27"` 따옴표를 빼면 60진수로 잘못 파싱되고,
`enclosure.size`(바이트)를 직접 계산해야 하고, 구독 뱃지 딥링크 5종을 공개 후 하나씩 채워야 하고,
긴 레퍼런스 링크 목록(어떤 회차 ~60개)을 수작업으로 쓴다.

**목표:** 참고 앱의 검증된 구조 — *Electron 은 얇은 셸(창·폴더 선택·생명주기만), 모든 로직은 Go
사이드카 HTTP 서버, UI 는 바이너리에 임베드된 폼 SPA* — 를 그대로 가져와, 마크다운을 건드리지 않고
에피소드를 편하게 관리한다. 기존 `internal/parser`(데이터 모델)·`internal/builder.BuildEpisodePage`
(미리보기)를 재사용한다.

## 아키텍처

```
Electron(desktop/main.js)  ──spawn──▶  Go 사이드카(cmd/app)  ──serve──▶  임베드 폼 UI(internal/editor/assets)
   창·폴더 선택·생명주기            EDITOR_PORT 출력·HTTP API            fetch 로 API 호출(IPC 아님)
```

- **Electron = 얇은 셸.** repo 폴더 결정(env→config.json→네이티브 picker, `content/episodes` 검증)
  → `server-bin` spawn(`-repo`) → stdout `EDITOR_PORT <n>` 파싱 → `http://127.0.0.1:<port>/_write/`
  로드. 단일 인스턴스·창 bounds·외부 링크·메뉴·종료 시 서버 kill. preload/IPC 불필요(UI 는 HTTP 만).
- **Go 사이드카.** 고정 loopback 49218(점유 시 OS 할당). `//go:embed` 로 UI 를 바이너리에 포함 →
  단일 자산. "IPC" 는 실제로는 `fetch` 로 호출하는 로컬 HTTP API.
- **패키징.** electron-builder 가 `build:server` 로 Go 바이너리를 먼저 빌드 → `extraResources` 로
  `.app` 에 동봉(server-bin→editor-server), 런타임에 `process.resourcesPath` 로 탐색.

## 데이터 모델 (`internal/editor/form.go`)

`parser.Frontmatter/Episode/Badges/Enclosure` 를 그대로 쓰고 폼/JSON 뷰만 추가한다.

- `EpisodeForm` — 프론트매터 전 항목 + 본문을 `Intro`(badges 마커 앞) / `References` / `Extra`
  (레퍼런스 뒤 `## 배경음악` 등)로 **무손실** 분해. 구조가 예상과 다르면 `Structured=false`,
  전체 본문을 `RawBody` 에 verbatim 보존(데이터 손실 0).
- `Reference{Text, URL, Indent}` — `[text](url)`(URL 있음) 또는 일반 텍스트(URL 빈값), `Indent` 로
  중첩(4칸/레벨) 표현. `parseLinkItem` 은 `emit(parse)==원본` 이 성립(괄호 포함 URL·`](` 안전).
- **설명2·배경음악 = 「배경음악 라이센스」 한 필드(프런트 전용).** description2 와 본문 `## 배경음악` 은
  형식이 늘 같아(「레퍼런스는 홈페이지 참고: <slug URL>」 + 음악 신용표기), UI 는 음악 한 필드만 받고
  슬러그로 레퍼런스 줄을 자동 생성해 둘을 구성한다. **백엔드 무변경** — hidden `f-description2`/`f-extra`
  가 로드 원본을 들고 있다가 음악/ID 를 실제 편집할 때만 재구성하므로, 미편집 회차는 바이트 동일
  (라운드트립/피드 골든 불변).
- **대본 링크 → 레퍼런스(`assist/links.go`·`analyze.go`).** `ExtractLinks` 가 대본에서 마크다운 링크
  (이미지 제외)와 맨 URL 을 문서 순서·URL 중복 제거로 추출하고(`utm_source=chatgpt.com` 은 항상 제거 —
  그 외 URL 은 대본 그대로; 제거는 dedupe 전에 수행해 클린 URL 과 utm 변형이 하나로 합쳐진다), 그 목록을 분석 프롬프트에 명시해 모델은
  **제목만** 붙인다(제목 규칙 `refTitleRules` — DESIGN.md 「레퍼런스 제목 규칙」과 동일). 목록에는 각 페이지의
  `<title>` 도 넣는다(`titles.go`, 2026-12-23): 동시에 8개, 한 페이지 9초, 전체 45초, 1MiB 까지 읽고, 못 읽은
  페이지는 빼고 진행한다. 프로젝트나 작성자를 드러내지 않는 User-Agent 를 쓴다. 응답은
  `reconcileRefs` 로 추출 목록과 대조: 모델이 빠뜨린 링크는 앵커 텍스트 → URL 순으로 폴백, 목록에 없는
  URL 은 폐기 — 결과는 항상 "대본의 링크 전부, 문서 순서, 정확히 한 번". `/api/assist/analyze` 가
  `references: [{title,url}]` 로 반환하고 UI 는 레퍼런스 행으로 채운다. 제한 시간: 분석 600초·일반 실행
  180초(게이트웨이 `timeoutSec`, `assist.AnalyzeTimeoutSec`/`assistRunTimeoutSec`) — 넘으면 게이트웨이의
  `timeout` 오류 문구가 그대로 보이고, UI 는 분석 중 경과 시간을 표시한다. **임포트는
  초안을 쌓지 않는다**: `POST /drafts` 에 `{id}` 를 보내면 find-or-create(`FindByEpisodeID`, 최신 우선)로
  같은 에피소드 id 의 기존 초안을 재사용하고, 클라이언트는 `state.importing` 가드로 분석 중 중복 임포트를
  차단한다(같은 대본 재분석 = 기존 초안 갱신).
- **description = 도입부에서 서버가 파생(`derive.go`).** 구조화 폼의 `description` 은 클라이언트 값을
  신뢰하지 않는다: `Store.Create`·`DraftStore.Save` 는 항상 `deriveDescription(Intro)`(마크다운
  링크 → 텍스트, trailing newline 1개)로 덮어쓰고, `Store.Update` 는 **도입부가 실제로 바뀐 경우에만**
  재파생하며 미변경 시 저장된 description 바이트를 유지한다(옛 회차의 줄바꿈 차이 재작성 → 피드 골든
  실패 방지). UI 는 구조화 모드에서 description 필드를 숨기고(원문 마크다운 모드에서만 노출), 대본
  분석 결과의 요약은 `f-intro` 를 채운다. 저장/생성 핸들러는 저장 후 재조회한 폼을 응답해 파생 값을
  그대로 반영한다.

## HTTP API (`internal/editor/editor.go`, `/_write/api/...`)

| 메서드·경로 | 동작 |
| --- | --- |
| `GET /api/episodes` | 목록(id/title/date/duration, 날짜 내림차순) |
| `GET /api/episodes/{id}` | `EpisodeForm`(프론트매터 + 본문 파싱) |
| `POST /api/episodes` | 생성(id 필수·중복 409) |
| `PUT /api/episodes/{id}` | 수정(path id 기준 — 본문 id 무시 → URL/guid 불변) |
| `DELETE /api/episodes/{id}` | 삭제 |
| `POST /api/preview` | 폼 → 메모리 Episode 합성 → `builder.BuildEpisodePage` 렌더 HTML(저장 없이) |

- 그 외 경로는 `public/` 정적 서빙(미리보기가 참조하는 `/styles.css`·`/badges/*`·`/images/*`).
  `/` → `/_write/` 리다이렉트. 미리보기는 반환 HTML 을 `<iframe srcdoc>` 에 주입(절대경로 자산이
  에디터 서버 오리진에서 해결).
- 스토어 에러 → HTTP 코드(400/404/409/500). `decodeForm` 은 `DisallowUnknownFields`.

## 초안(draft) → 발행 워크플로우 (`internal/editor/drafts.go`)

"새 에피소드"는 바로 발행하지 않고 **초안**을 만든다. 초안은 편집 중 자동 저장되고, 발행 전까지
사이트·피드에 보이지 않으며, **발행** 시 비로소 에피소드가 된다.

- **저장 위치·형식:** `content/drafts/*.json` (에피소드 마크다운 아님). 초안은 **`EpisodeForm` 전체**
  (목표 episode id·빈 필드·structured/raw·레퍼런스)를 보존해야 하는데, 에피소드 frontmatter 엔 id
  필드가 없으므로(파일명=id) JSON 이 자연스럽다. 사이트 빌드/피드는 `content/episodes` 만 읽어 초안은
  비공개. `content/drafts/` 는 `.gitignore`(로컬 작업 상태).
- **`DraftStore`** (주입식 `now` 로 결정적 테스트): `Create`(빈 폼·오늘 날짜·`draft-YYYYMMDD-HHMMSS`
  slug, 동초 충돌 시 `-2`), `List`(최근 수정 내림차순), `Get`/`Save`(자동저장)/`Delete`,
  `Publish`(폼→`Store.Create` 로 id 검증·중복 거부→초안 삭제).

| 메서드·경로 | 동작 |
| --- | --- |
| `GET /api/drafts` | 초안 목록(slug/title/id/updated) |
| `POST /api/drafts` | 빈 초안 생성 → `{slug, form}` |
| `GET/PUT/DELETE /api/drafts/{slug}` | 조회 / 저장(자동) / 삭제 |
| `POST /api/drafts/{slug}/publish` | 발행: `content/episodes/<id>.md` 기록 + 초안 삭제 → `{id}` |

- **UI:** 사이드바 **초안 섹션**(검색창과 에피소드 목록 사이, 비면 숨김). 초안 편집은 700ms 디바운스
  자동저장("편집 중…→저장 중…→저장됨"), **발행** 버튼은 최신 폼 flush 후 publish→에피소드로 전환.
  모드별 UI: 초안=id 편집·발행·자동저장 / 에피소드=id read-only·명시 저장. 발행은 파일만 기록하며
  배포(빌드/푸시)는 기존처럼 별도(git 미연동).
- **항목을 옮길 때(2026-12-23, `edit-session.mjs`):** 초안은 남은 변경을 저장한 뒤 옮기고, 저장에 실패하거나
  발행된 회차에 저장하지 않은 변경이 있으면 물어본다. 그동안 폼은 잠겨 있어(`inert`) 버려질 입력을 받지 않는다.
  빠르게 이어 누르면 마지막에 누른 항목이 열린다. mp3 분석·업로드가 끝났을 때 다른 항목이 열려 있으면 그
  항목의 길이·오디오 주소를 바꾸지 않는다. 창 닫기·새로 고침은 `beforeunload` 로 같은 규칙을 지킨다.

## 합성기 (`internal/editor/compose.go`) — 핵심 계약

**RSS 피드는 파싱된 프론트매터 값에만 의존하지 YAML 스타일에는 의존하지 않는다**
(`feed.go` 는 본문을 읽지 않음). 따라서 합성 결과가 **재파싱 시 동일한 `Frontmatter` 값**을 내면
`BuildFeed` 도 바이트 동일하다(실제 회차 전부로 확인하는 `TestComposedEpisodesProduceIdenticalFeed`).

- 프론트매터: `yaml.Marshal` 대신 **고정 키 순서 커스텀 직렬화**.
- title/description/description2: **리터럴 블록 스칼라 `|`** + chomping 지시자로 trailing newline
  정확 재현(`\n` 0개→`|-`, 1개→`|`, 2+개→`|+`). 콜론(`VCS: SCCS`)·여러 문단도 안전.
- `duration` 항상 큰따옴표(60진수 함정 차단). `badges` 는 비어있지 않은 필드만 struct 순서로.
- 본문: `intro + "\n\n<!--badges-->" + (refs? "\n\n## 레퍼런스:\n\n"+목록) + (extra? "\n\n"+extra)`.
  빈 섹션 생략(레퍼런스 없는 "Breaks" 회차에 빈 헤딩 안 생김).

### 정규화 주의 (1회 한정, 무해)

기존 파일을 도구로 저장하면 **프론트매터 스타일만** 1회 정규화된다(`title: >`→`|`, google 뱃지를
struct 순서로 이동). 측정: 23편 재출력 시 총 65줄 변경, **전부 프론트매터 스타일**, 본문(중첩
레퍼런스 포함)은 바이트 동일. **값·피드는 라운드트립/피드 동일성 테스트로 불변 증명**.

## UI (`internal/editor/assets/`, 프레임워크 없음)

- 목록 사이드바(검색·날짜 내림차순) + 구조화 폼(메타/오디오/뱃지/본문).
- 레퍼런스 행 편집(텍스트+URL+하위 들여쓰기 체크, 드래그 정렬).
- **mp3 드롭존 → size·duration 자동 채움 → R2 업로드**: 오디오 fieldset 의 드롭존에 mp3 를
  끌어놓거나 클릭 선택하면 `file.size` 와 숨은 `<audio>` 메타데이터(`MM:SS`)로 두 값을 채우고, 분석이
  끝나면 "R2 에 업로드" 버튼이 활성화된다. 업로드는 `/api/audio/upload`(multipart) → 사이드카가
  wrangler CLI 로 `retrotech` 버킷에 `<ID>.mp3` 로 put(`audio.go`). 업로드 직후 공개 URL 을
  `/api/audio/check` 로 재확인한다.
- **발행 전 enclosure 검증**: 발행 클릭 시 `/api/audio/check`(Range GET + 크기 비교)가 실패하면 경고
  confirm 을 거쳐야 발행된다.
- 미리보기 `<iframe srcdoc>`. 신규 시 id→enclosure URL 자동 생성, 수정 시 id read-only(guid 보호).

## AI Assist 사이드바 (`internal/editor/assist/`)

우측 사이드바의 AI 호출. 처음(2026-06)에는 참고 앱(blog.outsider.ne.kr)처럼 Claude·Codex·Gemini CLI 를 직접
셸 아웃하고 모델 목록(`catalog.go`)을 손으로 유지했다. **2026-11-29 부터 모든 호출이 llm-gateway 를 거친다**
(outsideris/retrotech#9). 게이트웨이 사용법은 llm-gateway 의
[앱 연결 안내](https://github.com/outsideris/llm-gateway/blob/main/docs/USAGE.md)가 원본이다.

- **클라이언트(`internal/llmgateway`):** USAGE.md 의 Go 클라이언트를 그대로 복사했다(게이트웨이 저장소가
  비공개라 모듈로 가져오지 않는다). 유닉스 소켓(`LLM_GATEWAY_SOCKET`, 없으면
  `~/.local/state/llm-gateway/gateway.sock`)으로 `GET /v1/models`·`POST /v1/run` 을 보낸다. RetroTech 의
  로직은 넣지 않는다 — 게이트웨이 쪽 안내가 바뀌면 다시 복사한다.
- **요청(`assist.go`):** `assist.Choice` 는 `{tier}` 또는 `{provider, model, effort}` 다. `Validate` 는 모양만
  본다(등급과 모델을 함께 주지 않는다, 둘 중 하나는 있다, effort·provider 는 모델과만). 등급·모델·effort 가
  이 Mac 에 있는지는 게이트웨이가 정하므로 앱에 모델 이름이 없다. `assist.Run` 은 `app: retrotech` 과
  `feature`(`run`, `analyze`, `research`), `timeoutSec` 를 붙이고, 앱 쪽 대기는 `timeoutSec` 보다 1분 길게
  둬서 게이트웨이의 `timeout` 오류가 먼저 오게 한다. 응답의 실제 `provider`·`model`·`effort`·`tier`·
  `durationMs`·`usage` 가 `Meta`(사용 내역)가 된다. 비용 항목은 없다(구독 한도가 준다).
- **오류:** `ErrorMessage` 는 게이트웨이의 `message` 와 `hint` 를 "메시지 — 고치는 방법" 으로 잇고,
  `HTTPStatus` 는 게이트웨이의 HTTP 상태를 그대로 쓴다. 게이트웨이가 꺼져 있으면 503 과
  "llm-gateway가 실행 중이 아닙니다 (소켓). 터미널에서 llm-gateway check 명령으로 상태를 확인하세요." 다. CLI 를
  직접 부르는 대체 경로는 없다.
- **선택지(`catalog.go`):** `GET /api/assist/models` 가 게이트웨이 `GET /v1/models` 를 사이드바용으로 바꾼다.
  등급마다 이 Mac 에서 시도할 후보(`Opus 5.5 high`, 한도로 건너뛰는 후보는 풀리는 시각), `visible`·`allowed`
  인 모델(값은 계열 이름 — 새 버전을 따라간다. 같은 계열이 둘이면 뒤의 것은 ID 로 고정), 모델별 effort,
  제공자 오류(`problems`). Fable 도 게이트웨이가 허용하면 그대로 보인다(2026-11-29 사용자 결정 — 이전의
  사용 크레딧 가드는 없앴다).
- **UI:** "모델 선택" 드롭다운의 기본값은 게이트웨이의 기본 등급(Standard)이다. 항목은 `Frontier · Fable 5.2 max`
  처럼 등급의 영어 이름(`assist.tierLabel` — 게이트웨이의 한국어 라벨은 쓰지 않는다)과 첫 후보이고, 아래 줄에 후보 순서(`Opus 5.5 high → GPT-6.2-Sol high`)를 보여 준다. 끝의
  **직접 선택**을 고르면 모델(`Claude · Opus 5.5`)과 그 모델의 effort 드롭다운이 열린다(처음에는 high).
  선택은 localStorage(`editor:assist-tier`·`-model`·`-effort`)에 남고, 목록에 없는 저장값은 기본값으로
  떨어진다. 게이트웨이가 꺼져 있으면 드롭다운에 "llm-gateway에 연결하지 못했습니다"와 이유가 보이고, 다음
  실행·분석 때 목록을 다시 받는다. **최근 사용 trace 3개**는 `제공자 · 모델 · effort · 등급 · 시간` 이다.
  디버그 모드 체크박스(대화창), ⌘/Ctrl+Enter 실행은 그대로다.
- **목록이 바뀔 때:** 선택지는 창을 열 때 받고, 창이 다시 보이거나 포커스를 얻을 때(`focus`·`visibilitychange`,
  30초에 한 번까지) 다시 받는다. 목록을 못 받았으면 다음 실행 때도 다시 받는다. 받은 목록이 같으면 다시 그리지
  않고, 다르면 다시 그리되 저장된 선택(등급, 직접 선택의 모델·effort)이 아직 있으면 유지한다(2026-11-29 사용자
  요청). 그래서 앱을 켜 둔 채 CLI 가 업데이트돼 새 버전이 나오면, 다른 창에 갔다 돌아올 때 드롭다운의 글
  (`Standard · Opus 5.6 high`)과 직접 선택의 모델 목록·"새 모델" 표시가 바뀐다. 등급이나 계열(`opus`)로 보낸
  요청은 그 전에도 게이트웨이가 요청 때 정하므로 바로 새 버전으로 실행되고 사용 내역에 그 모델이 찍힌다.
  게이트웨이는 시작할 때, 1시간마다, CLI 실행 파일이 바뀐 요청 때, 스스로 CLI 를 올린 직후에 목록을 다시 읽는다.
- **대본 import:** 사이드바 하단 드롭존(.md 드래그앤드롭/클릭). `POST /api/assist/analyze` 가 고른 등급이나
  모델로 대본을 분석해 `{title,id,description,references}` 를 추출(`assist.AnalyzeScript` —
  게이트웨이의 `schema` 로 모양을 고정하고 응답의 `json` 을 읽는다, `timeoutSec` 600). 결과로 **새 초안**을 만들어 채운다. 결과는 먼저 초안 파일에
  저장하고 그다음에 연다(`draft-form.mjs` 의 `saveScriptDraft`) — 초안을 만들지 못하면 열려 있던 항목은 그대로
  두고 가져오기 상태에 오류를 보여 준다.
- **인증:** 각 CLI 의 로그인은 사용자가 터미널에서 한다. 앱과 게이트웨이는 API 키를 보관하지 않는다.
- **PATH:** `cmd/app` 의 `injectLoginPath()` 는 이제 wrangler(R2 업로드)를 찾기 위해서만 필요하다.

## 빌드 / 실행

```bash
# Go 측(완전 검증 가능)
go test ./internal/editor/        # 라운드트립·피드 동일성·핸들러·스토어
go run ./cmd/app -repo .          # 사이드카 단독 기동 → http://127.0.0.1:49218/_write/

# 데스크톱 앱
cd desktop
npm install
npm start                         # build:server + electron .(개발 실행)
npm run dist                      # → dist/mac-arm64/RetroTech Editor.app (코드사이닝 없음)
```

## 테스트 (상세: [TESTS.md](../TESTS.md))

- `compose_test.go` — 23편 전수 라운드트립(프론트매터 값 동일 + 구조화 본문 바이트 동일 +
  `BuildFeed` 바이트 동일), 블록 스칼라 chomping, `parseLinkItem` 가역성, 빈 섹션 생략.
- `store_test.go` — CRUD·중복·미존재·unsafe id(path traversal)·본문 id 무시.
- `editor_test.go` — HTTP 핸들러 전수·에러 코드·미리보기·UI/자산 서빙.

## 미검증 / 후속

- **GUI 픽셀 렌더**: 개발 환경(디스플레이/Electron 헤드리스 제약)에서 미수행. 서버/API/자산/JS·
  패키징은 검증. 실제 화면은 `npm start` 또는 `.app` 으로 확인.
- 후속 후보: 미리보기에 `## 배경음악` 같은 raw 섹션 구조화, 회차 복제, 정렬/그룹 보기.
