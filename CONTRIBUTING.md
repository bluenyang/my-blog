# 기여 안내

작업 규칙의 원본은 [AGENTS.md](AGENTS.md)입니다. 사람과 에이전트가 같은 규칙을 따릅니다. 여기에는 사람이 처음 볼 요약만 둡니다.

## 준비

```bash
corepack enable
pnpm install                 # lefthook 훅 설치
bash script/init-loctx.sh    # 로컬 컨텍스트 폴더 (커밋되지 않음)
```

`core.hooksPath`가 설정돼 있으면 lefthook 설치가 건너뛰어집니다. `git config --unset core.hooksPath` 뒤 `pnpm exec lefthook install`을 실행하세요.

## 절차

1. 버전이 시작되면 `.agents/intent/vX.Y.Z.md`를 쓰고 승인을 받습니다.
2. 승인된 intent를 plan 단위의 spec(`.agents/spec/vX.Y.Z/plan-NN-*.md`)으로 나누고 승인을 받습니다.
3. plan 하나에 브랜치 하나: `<type>/vX.Y.Z-<slug>`. 작은 커밋으로 구현합니다.
4. 테스트, 리뷰(`script/review.sh`), 시나리오 테스트(`script/scenario.sh`) 결과를 PR 본문에 요약합니다.
5. PR은 사람이 **Rebase and merge**로 머지합니다. 서로 쌓인 브랜치는 `gh stack`으로 관리합니다.

`master`에는 직접 커밋하지 않습니다.

## 커밋

[Conventional Commits](https://www.conventionalcommits.org/): `<type>(<scope>): <subject>`. 제목은 소문자로 시작하고 마침표를 찍지 않습니다.
`commit-msg` 훅이 검사합니다. 예: `feat(server): add post renderer`, `docs: 설치 문서 추가`.

Rebase and merge라서 커밋이 그대로 `master`에 남습니다. 포맷만 바꾼 변경은 따로 커밋하고, "wip" 같은 커밋은 PR 전에 정리합니다.

## 검사

| 언제            | 무엇                                                          |
| --------------- | ------------------------------------------------------------- |
| commit          | oxlint, oxfmt, golangci-lint (스테이징된 파일만), 커밋 메시지 |
| push            | trufflehog, Go 단위 테스트                                    |
| CI (PR, master) | 린트, 포맷, 비밀값, 테스트, 빌드                              |

훅을 `--no-verify`로 건너뛰지 마세요.

## 릴리스

GitHub Actions의 **Release**를 직접 실행합니다(`gh workflow run release.yml -f bump=minor -f dryrun=true`).
처음엔 `dryrun=true`로 확인하고, 다시 `dryrun=false`로 실행합니다. 만들어진 릴리스 초안은 내용을 확인한 뒤 공개합니다.
