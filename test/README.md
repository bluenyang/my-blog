# test

저장소 수준의 테스트. 각 앱의 단위 테스트는 그 앱 안에 둔다(`apps/server/**/*_test.go`, `apps/web/**/*.test.ts`).

| 폴더         | 무엇                                                                        | 언제 돈다                                     |
| ------------ | --------------------------------------------------------------------------- | --------------------------------------------- |
| `script/`    | `script/*.sh` 테스트 (`bash test/script/run.sh`)                            | 로컬, CI                                      |
| `e2e/`       | 브라우저로 web을 끝까지 확인하는 테스트                                     | 로컬, CI. **pre-commit에는 절대 걸지 않는다** |
| `scenarios/` | 기능 테스트 시나리오 문서. Gemini가 `script/scenario.sh`로 실행한다         | plan이 끝났을 때                              |
| `fixtures/`  | 여러 테스트가 함께 쓰는 고정 데이터 (마크다운 샘플, Directus 내보내기 샘플) |                                               |

시나리오는 `scenarios/_template.md`를 복사해서 쓴다.
