# 보안 정책

## 지원 버전

가장 최근 릴리스만 보안 수정을 받습니다.

## 취약점 신고

공개 이슈로 올리지 마세요. GitHub의 **Private vulnerability reporting**(저장소의 Security 탭 → Report a vulnerability)으로 알려 주세요.

신고에 담아 주시면 좋은 것:

- 영향받는 구성 요소(server, web, adapter)와 버전 또는 커밋
- 재현 절차
- 예상되는 영향

받은 신고는 7일 안에 확인하고, 수정 계획을 알려 드립니다. 수정이 배포되기 전까지 내용을 공개하지 말아 주세요.

## 범위

- 범위 안: 이 저장소의 코드, 컨테이너 이미지(`ghcr.io/bluenyang/my-blog-*`), 공개 API(`blogapi.bluenyang.kr`)
- 범위 밖: 서비스 거부 공격, 자동 스캐너의 결과만 붙인 신고, 제3자 서비스(Cloudflare, GitHub)의 문제
