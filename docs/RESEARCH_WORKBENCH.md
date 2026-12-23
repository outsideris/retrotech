# 문단별 추가 조사 리더

기존 로컬 HTML의 본문을 읽으면서 문단별로 질문하고, 원자료를 확인한 보충 내용을 같은 위치에 쌓는다. 공개 사이트·RSS·에피소드 대본과 별개인 로컬 도구다.

## 실행

`go.mod` 에 적힌 버전 이상의 Go 로 **지속되는 경로**에 바이너리를 만든다. `cmd/build`는 `dist`를 정리하므로 연구 바이너리는 `dist` 밖에 둔다.

```sh
mkdir -p .local-bin
go build -o .local-bin/retrotech-research ./cmd/research
.local-bin/retrotech-research -report '/absolute/path/to/report'
```

보고서 폴더에 짝이 맞는 `index.html`과 `research.md`가 있어야 한다. 현재 RetroTech HTML의 `<article class="prose">` 구조와 Markdown 문단을 대응한다. 임의의 웹페이지를 변환하는 기능은 아니다. 경로에 `episodes`가 있으면 거부한다.

첫 실행은 원본을 `.research/base.html`, `.research/base.md`에 보존하고 UI를 HTML에 삽입한다. 폴더의 `start-research.command`를 실행하면 연결 프로그램만 시작한다. **새 브라우저 창을 열지 않는다.** `index.html`을 파일로 열어 둔 채 오른쪽 사이드바에서 바로 질문할 수 있다. 실행 터미널은 열어 두어야 하며, 닫거나 컴퓨터를 재시작하면 연결 프로그램을 다시 실행해야 한다. 서버 없이 HTML을 열어도 본문과 저장된 추가 내용은 읽을 수 있다.

기본 포트는 `49327`이고 점유 중이면 운영체제가 빈 포트를 고른다. `-port 0`으로 처음부터 자동 배정할 수 있다. `7800–7899`는 terrarium 예약 대역이라 거부한다. `127.0.0.1`에만 바인딩하며 상시 서비스로 등록하지 않는다.

### 조사 스킬

리더는 `-skill` 폴더의 `SKILL.md`, `references/research-dossier.md`, `references/story-research-checks.md`, `references/follow-up-learnings.md`를 질문마다 함께 보낸다. **스킬에 남길 점**도 이 폴더에 쓴다. 이 폴더는 Codex 스킬 `research-retrotech`이고, Codex로 새 에피소드를 조사할 때도 같은 스킬을 쓴다.

- 원본은 `~/Dropbox/Documents/retrotech/skills/research-retrotech`이다. 각 Mac에서는 Codex가 사용자 스킬을 읽는 `~/.agents/skills/research-retrotech`를 원본에 심볼릭 링크로 연결한다. `-skill` 기본값도 이 링크다.
- 새 Mac에서는 dotfiles 셋업의 `dotfiles link`(`~/Dropbox/App/dotfiles`의 manifest 항목)가 이 링크를 만든다(2026-10-31). dotfiles 없이 만들 때는 `mkdir -p ~/.agents/skills && ln -s ~/Dropbox/Documents/retrotech/skills/research-retrotech ~/.agents/skills/research-retrotech`.
- 리더는 시작할 때 `-skill` 폴더에 `SKILL.md`가 없으면 실행하지 않고 그 경로를 알려 준다. 링크가 없거나 끊겼거나 Dropbox 동기화가 끝나지 않은 경우다(2026-10-31). 그 전에는 읽지 못한 스킬 파일을 건너뛰고 조사해서, 스킬이 없어진 것을 몇 주 동안 몰랐다.
- `~/.codex/skills`에는 두지 않는다. 그 폴더는 Codex가 설치·관리하는 스킬 자리이고, 두 곳에 있으면 Codex 스킬 목록에 두 번 나온다.
- 2026-10-31 복구: 스킬은 M1 Max의 `~/.codex/skills`에만 있다가 M5 Max로 옮길 때 빠졌고, M1 Max를 포맷하면서 사라졌다. 그동안 리더는 스킬 없이 조사했다. Codex 앱에 남은 옛 대화 기록과 보고서 `versions/`의 백업으로 먼저 되살렸고, 이어서 M1 Max의 Time Machine 백업(NAS, 포맷 전 10/11 13:05 스냅숏)에서 원본 폴더를 받아 대조했다. 7개 파일 중 5개는 복구본과 같았다. `references/research-dossier.md`는 원본으로 바꿨고, `references/interactive-research.md`는 원본(9/30)에서 모델 문단의 이름과 날짜만 지금 목록(GPT-6.1 Sol)에 맞췄다. 지금 스킬은 그 한 줄을 빼면 원본과 같다. 2026-11-29 게이트웨이 전환에 맞춰 같은 파일의 모델 문단(이제 등급과 직접 선택을 안내한다)과 CLI 실행을 말하는 세 문장을 고쳤다.

## 읽기와 조사

1. `start-research.command`를 실행하고 기존 `index.html`을 연다. 사이드바의 **연결됨** 표시를 확인한 뒤 문단을 클릭하거나 장을 고른다.
2. 질문·모델·깊이를 선택하고 **조사하기**를 누른다. 보고서당 한 건씩 실행한다.
3. 결과는 해당 문단 뒤에 **추가 조사**로 저장된다. 질문, 날짜, 모델, 근거 위치와 출처가 함께 남고 정정이면 별도 표시된다. 결과가 도착해도 본문 위치를 유지한다.
4. **원래 장면**, **본문의 추가 내용**, **이어서 질문**으로 이동한다. 대화는 기본적으로 선택한 장만 보여 주며 전체 보기로 바꿀 수 있다.
5. **추가 내용** 탭에서 본문에 보일 항목을 숨기거나 복원한다. 조사 기록은 삭제하지 않는다.
6. 충분히 읽고 정리한 뒤 **스킬에 남길 점**에서 규칙 초안을 편집·선택하고 반영한다. `references/follow-up-learnings.md`에 일반화된 점검 질문이 쌓이고 SKILL.md가 이를 연결한다. 스킬 변경 전 사본은 `.research/skill-backups`에 보관한다. 동일 규칙은 중복 저장하지 않는다.

## 모델과 로그인

조사는 이 Mac의 [llm-gateway](https://github.com/outsideris/llm-gateway)가 실행한다(2026-11-29부터). 리더는 Claude·Codex CLI를 직접 실행하지 않고, 모델 목록·로그인·격리·한도·오류 문구를 게이트웨이에 맡긴다. 게이트웨이는 각 Mac에 terrarium으로 설치되어 있고 소켓은 `~/.local/state/llm-gateway/gateway.sock`(`LLM_GATEWAY_SOCKET`으로 바꿀 수 있다)이다. 게이트웨이 사용법과 등급별 후보는 llm-gateway의 [앱 연결 안내](https://github.com/outsideris/llm-gateway/blob/main/docs/USAGE.md)에 있다.

- **조사 모델** 메뉴는 연결할 때 게이트웨이에서 받은 목록(`GET /api/models` → 게이트웨이 `GET /v1/models`)으로 채운다. 리더에는 모델 이름이나 effort 목록이 없다.
- 기본은 **등급**이다. Frontier·Deep·Standard·Light 가운데 고르면 게이트웨이가 모델과 effort를 정하고 새 버전을 따라간다. 처음 열면 게이트웨이의 기본 등급(Standard)이다. 화면에는 게이트웨이의 한국어 라벨 대신 영어 이름을 쓴다. 메뉴 아래에 그 등급이 이 Mac에서 시도할 모델이 순서대로 보인다. 제공자를 정하지 않으므로 앞 후보가 한도에 걸리면 다음 후보가 답한다.
- **직접 선택**을 고르면 지금까지처럼 모델과 깊이(effort)를 고른다. 모델은 계열 이름(`opus`, `sol`)으로 보내 새 버전을 따라가고, 깊이는 고른 모델이 받는 값만 보인다(처음에는 high).
- 원자료를 여럿 대조하는 질문은 **Deep**(Opus·Sol xhigh)이 맞다. 짧은 사실 확인은 **Standard**로 충분하다.
- 게이트웨이는 Fable을 막지 않고 Frontier 등급의 첫 후보로 쓴다. 리더도 Fable을 빼지 않는다(2026-11-29 사용자 결정). 이전에는 `-p` 실행이 사용 크레딧 청구 전에 묻지 않는다는 이유로 Fable을 뺐다.
- 메뉴는 HTML이 연결될 때 받고, 탭이 다시 보이거나 포커스를 얻을 때(30초에 한 번까지) 다시 받는다. 목록이 바뀌었으면 메뉴를 다시 그리고 저장된 선택은 유지한다. 그래서 열어 둔 채로 CLI가 업데이트돼 새 버전이 나오면, 다른 창에 갔다 돌아올 때 메뉴의 글과 직접 선택의 모델 목록이 바뀐다. 등급이나 계열로 보낸 질문은 그 전에도 게이트웨이가 요청 때 정하므로 바로 새 버전이 답한다.
- 추가 조사에는 **실제로 답한 모델과 effort**가 남는다. 등급으로 물었으면 게이트웨이가 고른 모델이다. 게이트웨이 이전에 저장된 조사는 그때 고른 모델 이름을 그대로 보여 준다.

로그인은 각 CLI에서 한다(`claude auth login`, `codex login`). 리더와 게이트웨이는 API 키를 읽거나 저장하지 않는다. 게이트웨이가 꺼져 있으면 메뉴에 "llm-gateway에 연결하지 못했습니다"와 확인 방법(`llm-gateway check`)이 보이고 **조사하기**가 꺼진다. 사이드바가 몇 초마다 다시 확인하므로 게이트웨이를 켜면 새로 고치지 않아도 메뉴가 채워진다.

2026-11-29 이전에는 리더가 큐레이션한 짧은 목록(GPT-6.1 Sol·GPT-6 Astra·Sonnet 5.5·Opus 5.5, medium·high·xhigh)을 `internal/editor/assist/research.go`와 `panel.html`에 두고 CLI를 직접 실행했다. 그 목록과 갱신 절차는 게이트웨이 전환으로 없앴다.

## 저장과 오류 처리

- `.research/state.json`: 질문, 상태, 결과, 출처, 숨김 여부, 반영한 규칙. 보고서와 함께 폴더 전체를 백업한다.
- 기존 대화 세션을 이어 쓰는 대신 본문과 관련된 이전 조사 최대 4건을 매 요청에 전달한다. 2026-11-29 이전 실행이 남긴 `.research/jobs/<id>/`(CLI 스키마·결과 파일)는 더 쓰지 않으며 지워도 된다.
- HTML·Markdown은 보존된 원문과 표시할 추가 항목에서 다시 생성한다. 원문은 수정하지 않는다. **정정**도 출처와 함께 별도 블록으로 읽는다.
- 다른 프로그램이 HTML 또는 Markdown을 수정하면 해시 충돌로 저장을 중단한다. 외부 변경을 덮어쓰지 않는다. 수동 본문 재편집 후 기존 조사 앵커를 옮기는 기능은 없다. 먼저 폴더를 복사해 보존하고, 새 본문은 새 보고서 폴더로 시작한다.
- 일반적인 쓰기 실패에서는 직전 HTML·Markdown 쌍을 복구한다. 쓰기 도중 프로세스·전원이 강제 종료되어 상태와 파일이 어긋나면 자동 덮어쓰기 대신 충돌로 중단한다. `.research/base.*`와 상태·백업을 확인해 복구해야 한다.
- 완료 결과를 저장하지 못하면 `.research/unsaved-<id>.json`에 결과를 별도로 남긴다. 서버 재시작 시 중단된 요청은 실패로 표시하며 질문을 다시 작성할 수 있다.
- 조사 제한은 15분이다(게이트웨이의 최대 `timeoutSec` 900초). 넘으면 게이트웨이의 시간 초과 문구로 실패한다. 취소하면 게이트웨이 연결을 끊고, 게이트웨이가 CLI를 멈춘다. 출력 스키마가 잘못되면 본문에 넣지 않고 실패 사유를 표시한다.
- 게이트웨이 오류(한도, 로그인 필요, 시간 초과 등)는 게이트웨이의 문구와 고치는 방법을 그대로 조사 실패 사유로 보여 준다. 게이트웨이는 실행이 끝난 뒤 한 번 답하므로 조사 중에는 고정된 진행 문구 하나만 보인다.

## 구조와 접근 범위

`cmd/research` → `internal/research`(HTTP·상태·앵커·HTML/Markdown 렌더·스킬 반영) → `internal/editor/assist/research.go`(게이트웨이 요청) → `internal/llmgateway`(llm-gateway 클라이언트). 브라우저 UI는 Go 바이너리에 임베드되고 보고서에 인라인으로 들어간다. 새 런타임 패키지 의존성은 없다.

요청은 `app: retrotech`, `feature: research`, `web: search`, 결과 JSON 스키마, `timeoutSec: 900`이다. 게이트웨이가 CLI를 빈 임시 디렉터리에서 사용자 설정·훅·MCP·파일·셸 도구 없이, 웹 검색만 켜서 실행한다(Codex는 하위 에이전트도 끈다). 모델은 보고서 파일을 읽지 못하므로 필요한 본문과 이전 조사는 프롬프트에 넣는다. 결과의 텍스트와 URL을 검증·이스케이프한 후 앱이 고정 경로에 기록한다.

HTTP는 보고서와 지정 API만 제공한다. Host를 검증하고 변경 요청은 JSON·전용 헤더를 요구한다. 같은 Origin에서 사용하거나, 파일 페이지(`Origin: null`)가 보고서별 연결 토큰을 보낼 때만 API 연결을 허용한다. 파일 페이지의 CORS preflight는 API 경로에 한정하며 실제 요청마다 토큰을 검사한다. 외부 웹사이트 Origin에는 허용하지 않는다. 연결 토큰은 `.research/browser-token`과 로컬 HTML에만 보관하고 URL·로그에 넣지 않는다. 임의 파일 읽기·셸 명령을 API로 받지 않는다. 모델은 등급이나 모델·effort로만 받고, 그 값이 이 Mac에 있는지는 게이트웨이가 자기 목록으로 검사한다. 스킬 반영은 사용자의 선택 버튼으로만 실행하며, 주제별 사실을 공통 규칙으로 자동 승격하지 않는다.

## 연결이 안 될 때

- 사이드바는 최초 연결과 연결 끊김을 구분해 표시하고 5초마다 다시 연결한다. **지금 다시 연결**로 즉시 재시도할 수 있다. 연결이 돌아오면 같은 화면에서 계속하며 질문 초안·선택 문단·본문 위치를 유지한다.
- 서버가 꺼져 있으면 `start-research.command`를 실행한다. HTML 자체에는 임의의 로컬 프로그램을 실행할 권한이 없으므로 브라우저만으로 꺼진 연결 프로그램을 시작할 수는 없다.
- 브라우저가 로컬 네트워크 접근 허용을 요청하면 이 보고서에 허용한다. 파일 URL의 출처 처리는 Chrome에서 검증했다.
- 업데이트 전 HTML을 이미 열어 둔 경우 한 번 새로 고친다. 메뉴는 연결할 때 받은 목록이라, 그 뒤 게이트웨이에서 모델이 사라지면 게이트웨이가 "이 Mac에 없는 모델" 오류를 돌려준다. 새로 고치면 새 목록을 받는다.
- 메뉴에 "llm-gateway에 연결하지 못했습니다"가 보이면 터미널에서 `llm-gateway check`로 게이트웨이를 확인한다. terrarium 설치본의 상태는 `terrarium client status`, 로그는 `terrarium client logs llm-gateway`로 본다. 다른 프로그램이 포트를 차지해서 서버가 새 포트로 시작한 경우에도 생성된 HTML을 새로 고치면 새 주소를 사용한다.
- 2026-09-24 수정 전에는 파일로 열면 채팅 연결을 건너뛰고 다른 주소로 이동하게 했다. 현재 버전은 파일 HTML에서 직접 연결한다. 기존 서버가 종료된 상태라면 수정 여부와 별개로 다시 실행해야 한다.
