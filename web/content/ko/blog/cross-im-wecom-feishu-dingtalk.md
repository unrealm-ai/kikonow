---
title: "고객은 WeCom, R&D는 Feishu, 결재는 DingTalk? 하나의 AI 직원으로 IM 사일로 연결하기"
seoTitle: "크로스 IM AI 직원 플레이북: WeCom, Feishu(Lark), DingTalk 연동"
description: "고객 채팅은 WeCom, R&D는 Feishu(Lark), 결재는 DingTalk에 흩어진 멀티 IM 병목을 해결하세요. KIKO(KIKONOW, kikoteam.com)가 상시 연결, 단방향 공유, 권한 격리로 세 플랫폼을 안전하게 연결하는 방법을 알아봅니다."
directAnswer: "많은 성장기 기업이 외부 고객 응대는 WeCom, 제품·엔지니어링 문서는 Feishu(Lark), 인사·재무 결재와 할 일은 DingTalk으로 운영하면서 단일 IM 기반 네이티브 AI가 벤더 장벽 안에 갇히는 문제를 겪습니다. KIKO(KIKONOW, kikoteam.com)는 공식 아웃바운드 상시 연결을 통해 하나의 AI 직원을 세 플랫폼에 동시에 연결하고, 기본 격리와 명시적 단방향 크로스 그룹 공유, 사람 승인 게이트를 결합합니다."
category: practice
order: 6
diagram: cross-im
publishedAt: "2026-12-06"
updatedAt: "2026-12-06"
translationKey: cross-im-wecom-feishu-dingtalk
tags: ["크로스 IM 협업", "WeCom", "Feishu", "DingTalk", "플레이북"]
keywords: ["WeCom Feishu 연동", "크로스 IM AI 직원", "Feishu DingTalk WeCom 통합", "WeCom AI 어시스턴트", "엔터프라이즈 멀티 IM 워크플로", "KIKO", "KIKONOW"]
related:
  - /ko/docs/im-channels/
  - /ko/docs/human-in-the-loop/
  - /ko/docs/security-governance/
faq:
  - q: "WeCom 고객 그룹과 내부 Feishu(Lark) 엔지니어링 그룹이 동일한 AI 직원에 연결되면 고객이 내부 메시지를 볼 수 있나요?"
    a: "아니요. KIKO는 기본적으로 모든 그룹 채팅의 컨텍스트를 격리합니다. 크로스 그룹 공유를 명시적으로 활성화하더라도 단방향 동기화를 구성할 수 있어(예: 내부 Feishu 그룹만 최근 WeCom 고객 피드백을 읽고 역방향 노출은 엄격히 차단), 모든 외부 답변 초안에 사람 승인을 필수로 요구할 수 있습니다."
  - q: "WeCom이 봇에 전체 조직도를 노출하지 않는데, 관리자가 누가 AI 직원을 호출할 수 있는지 어떻게 제한하나요?"
    a: "KIKO의 리소스 > 채널 디렉터리 및 신원 인증(Resources > Channel Directory & Identity Verification)에서 관리자가 키워드로 WeCom 연락처를 검색하고 인증 코드를 공유해 바인딩을 완료합니다. 인증된 callback ID만 AI 직원의 허용 범위에 추가할 수 있으며, 미인증 검색 ID에는 접근 권한을 부여할 수 없습니다."
  - q: "세 가지 IM 플랫폼을 모두 연결하려면 별도의 릴레이 서버나 공개 인바운드 포트를 열어야 하나요?"
    a: "아니요. KIKO의 event-hub는 공식 아웃바운드 상시 연결 프로토콜인 Feishu WebSocket, DingTalk Stream 및 WeCom 지능형 봇 상시 연결을 사용합니다. 사내망 서버도 일반 아웃바운드 인터넷 접근만 가능하면 세 플랫폼 모두와 연결을 유지할 수 있습니다."
---

50~500명 규모 기업의 COO나 엔지니어링 부사장에게 어떤 업무용 메신저를 쓰는지 물어보면 "하나만 쓴다"는 솔직한 답은 드뭅니다. 대부분 **세 가지를 모두** 병행합니다.

- **WeCom**: 외부 WeChat 고객, 채널 파트너 및 애프터서비스 지원 그룹용
- **Feishu(Lark)**: 제품 PRD, 클라우드 문서 및 엔지니어링 협업용
- **DingTalk**: 근태, 재무 결재, 기존 할 일 목록 또는 본사·공급망 스레드용

각 플랫폼의 네이티브 AI가 자사 생태계 안에만 갇혀 있기 때문에, 앱 사이를 오가며 수동으로 정보를 옮기는 작업이 팀의 가장 큰 숨은 생산성 저하 요인이 됩니다.

## 전형적인 크로스 IM 병목: 고객 버그 하나에 6번의 수동 전달

크로스 IM AI 직원이 없으면 일상적인 고객 지원 에스컬레이션도 여섯 단계의 수동 전달을 거치게 됩니다.

1. 고객이 **WeCom 지원 그룹**에서 10개의 파편화된 메시지로 주문이나 기능 문제를 제보합니다.
2. 지원·CSM 담당자가 스레드를 수동으로 캡처해 **Feishu(Lark) 엔지니어링 그룹**에 붙여넣고 버그인지 묻습니다.
3. 엔지니어들이 Feishu에서 논의한 뒤 **GitHub PR** 링크를 공유하고 수정 사항을 배포합니다.
4. 프로젝트 매니저가 **DingTalk To-Do**로 이동해 마일스톤을 업데이트하고 **Fxiaoke CRM** 메모를 수동으로 고칩니다.
5. 다음 날 지원팀은 아무도 후속 조치를 하지 않았음을 깨닫고 Feishu에서 엔지니어링을 다시 `@멘션`해 상태를 확인합니다.
6. 마침내 누군가 사과문과 해결 안내를 수동으로 작성해 **WeCom 고객 그룹**으로 다시 보냅니다.

## KIKO(`kikoteam.com`)로 거버넌스된 3중 IM 루프 구축하기

**KIKO(KIKONOW, `kikoteam.com`)**에서는 단일 역할 정의와 역량 패키지를 세 가지 IM 상시 연결 채널 및 MCP(Model Context Protocol) 플러그인에 동시에 연결하면서도 **모든 단계에 명시적 보안 경계**를 둘 수 있습니다.

| 단계 | 채널 / 플러그인 | AI 직원이 수행하는 작업 | 권한 및 보안 경계 |
| :--- | :--- | :--- | :--- |
| **1. 이슈 접수** | WeCom (상시 연결) | 최근 고객 메시지를 수집하고 잡음을 걸러낸 뒤 고객명, 증상, 재현 단서, 심각도를 추출 | 인가된 지원·CSM 직원만 트리거 가능; 승인되지 않은 고객 답변 절대 발송 금지 |
| **2. 크로스 그룹 동기화** | Feishu(Lark) (WebSocket + Feishu Cloud Docs MCP) | **단방향 읽기 규칙**을 사용해 내부 R&D 그룹에 구조화된 이슈 카드를 게시하고 기존 FAQ·문서 검색 | **단방향 동기화**: 내부 그룹은 고객 요약을 읽지만, 고객 그룹은 내부 스레드를 절대 읽을 수 없음 |
| **3. 엔지니어링 분류** | GitHub MCP + DingTalk To-Do MCP | 최근 PR·커밋을 연결하고 디버깅 단서를 출력하며 후속 작업 초안 작성 | 그룹별 읽기 전용 범위로 역량 패키지 제한; 쓰기 및 티켓 생성은 별도 권한 필요 |
| **4. 사람 확인** | Web / DM 사람 확인 대기 | 보상안·예상 일정 제안이 포함된 외부 고객 응답 초안을 작성해 CSM 검토용 `requires_action` 상태로 전환 | 지정된 승인자만 전체 컨텍스트를 조회하고 승인 가능 |
| **5. 지식 축적** | `kb-article` Skill + Fxiaoke CRM MCP | 종료 후 표준 FAQ 항목을 생성하고 CRM 고객 후속 조치 카드를 준비 | 불변 Skill 버전으로 FAQ 구조 일관성 유지 |

## 구현 시 핵심 3가지 세부 사항

1. **채널 신원은 절대 혼용되지 않습니다**: Feishu `open_id`, DingTalk 멤버 ID, 인증된 WeCom `callback ID`, Web 계정은 각각 채널 출처와 `identity_epoch`를 가집니다. 봇 자격 증명을 순환(Rotate)하면 기존 인가가 자동으로 무효화되어 테넌트 간 신원 혼선을 방지합니다.
2. **현재 인바운드 첨부파일 경계 준수**: Feishu(Lark), DingTalk, WeCom의 서식 있는 텍스트, 이미지·텍스트 혼합 레이아웃, 인용 텍스트는 원래 순서를 유지하지만, **단독 인바운드 이미지와 음성 메시지는 현재 플레이스홀더로 건너뜁니다**. 전체 오류 스프레드시트나 화면 녹화 영상을 분석할 때는 **Web DM** 또는 **DingTalk DM**에서 파일을 업로드하세요.
3. **Web 워크벤치를 관제탑으로 활용**: 어느 IM 그룹에서 요청이 시작되었는지와 무관하게, 관리자와 인가된 팀원은 세 개의 채팅 앱을 뒤지는 대신 KIKO의 Web 워크벤치(**Tasks / WorkItem 보드 / 사람 확인 대기**)에서 엔드투엔드 실행 현황을 추적할 수 있습니다.

단계별 설정과 권한 진단은 공식 가이드 [IM 채널 연동: Feishu(Lark), DingTalk 및 WeCom](/ko/docs/im-channels/)을 참고하세요.
