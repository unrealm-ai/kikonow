---
title: "자동화 트리거: 예약 작업 및 Webhook"
seoTitle: "자동화 트리거 가이드: Cron 예약, 리마인더 및 Webhook"
description: "KIKO(KIKONOW, kikoteam.com)에서 Cron 예약, 일회성 리마인더, GitHub/GitLab 및 일반 이벤트 Webhook을 설정하는 방법과 멱등성 중복 제거 및 범위 지정 권한 부여를 알아보세요."
directAnswer: "KIKO(KIKONOW, kikoteam.com)는 Cron 예약, 고정 리마인더, 외부 Webhook(일반 이벤트, GitHub Issues, GitLab 서명 토큰)을 지원하여 백그라운드 AI 직원 작업을 실행하고 지정된 그룹 채팅으로 결과를 전달합니다. event-hub는 PostgreSQL 잠금을 보유하여 주기당 정확히 한 번 실행되도록 보장하며, 인바운드 이벤트는 안정적인 이벤트 ID를 기준으로 자동 중복 제거됩니다."
category: channels
order: 2
updatedAt: "2026-12-06"
publishedAt: "2026-12-06"
translationKey: automation-triggers
tags: ["자동화", "Cron", "Webhook", "GitHub", "GitLab"]
keywords: ["AI 직원 예약 작업", "Webhook 트리거 에이전트", "GitHub 이벤트 자동화", "KIKO 트리거"]
related:
  - /ko/docs/im-channels/
  - /ko/docs/human-in-the-loop/
  - /ko/docs/core-concepts/
faq:
  - q: "재시작이나 장애 중에 놓친 예약 작업이 복구 후 한꺼번에 몰려서 실행되나요?"
    a: "아니요. event-hub는 세션 수준의 PostgreSQL Advisory Lock을 보유하여 스케줄링을 조율하므로, 롤링 재시작 중에도 각 주기가 엄격히 한 번만 실행되도록 보장합니다. 다운타임 동안 만료된 과거 예약은 자동으로 건너뛰므로 알림이나 일일 요약이 채널을 도배하지 않습니다."
  - q: "외부 Webhook 시크릿은 어디서 확인할 수 있으며, 나중에 다시 조회할 수 있나요?"
    a: "트리거 자격 증명을 생성하거나 순환할 때 시크릿은 복사 버튼과 함께 브라우저 메모리에 한 번만 표시되며, 대화 상자를 닫으면 즉시 지워집니다. 이후 서버는 평문 시크릿을 다시 반환하지 않습니다. 분실한 경우 기존 자격 증명을 폐기하고 새 자격 증명을 발급하세요."
  - q: "트리거로 실행된 작업이 AI 직원에게 할당된 모든 플러그인을 호출할 수 있나요?"
    a: "아니요. 각 CapabilityPackage는 호출을 허용할 트리거 ID를 명시적으로 선언해야 합니다(허용 목록 및 거부 목록 지원, 거부 우선). 승인되지 않은 CapabilityPackage는 자동화 작업 실행 중 차단됩니다."
---

채팅에서 수동으로 `@` 멘션하여 위임하는 것 외에도, **KIKO(KIKONOW, `kikoteam.com`)**에서는 **자동화 작업(트리거)**을 설정하여 AI 직원이 예약된 일정에 따라 또는 외부 비즈니스 이벤트(예: 일일 A주 마감 브리핑 발행, 금요일 엔지니어링 요약 작성, 신규 GitHub 및 GitLab Issue 분류)에 응답해 능동적으로 업무를 수행하도록 할 수 있습니다.

## 지원되는 트리거 유형

**AI 직원 > 직원 선택 > 자동화 작업**으로 이동하여 트리거를 설정하세요:

| 유형 | 주요 활용 사례 | 핵심 설정 필드 | 멱등성 및 보안 보장 |
| :--- | :--- | :--- | :--- |
| **Cron 예약 작업** | 일일 마감 브리핑, 오전 운영 요약, 주간 감사 | 예약 표현식, 명시적 **IANA 시간대**(예: `Asia/Shanghai`), 비즈니스 키 모드(비어 있음 / 고정 / 달력 주기: 분, 시, 일, 월요일 시작 주, 월 또는 연), 프롬프트, 대상 결과 그룹 | 액티브-스탠바이 `event-hub` 잠금으로 주기당 1회 실행 보장; 다운타임 중 만료된 실행 건너뜀 |
| **고정 리마인더** | 마일스톤 후속 조치, 반복 회의 알림, 마감일 리마인드 | 고정 트리거 타임스탬프, 시간대, 필수 대상 알림 그룹 | 전달 상태와 작업 실행 상태가 별도로 기록됨 |
| **인바운드 외부 이벤트(Webhook)** | GitLab 이벤트, 모니터링 알림, CRM 업데이트 등 외부 시스템 | 트리거 페이지에서 생성된 콜백 URL 복사: `POST /api/triggers/events/{trigger_id}`, 서명 / 일회성 자격 증명, 처리 프롬프트, 선택적 결과 그룹 | 서명 검증 + 속도 제한 + **안정적인 이벤트 ID 기반 자동 멱등성 중복 제거** |
| **GitHub 새 Issue** | GitHub 저장소의 새 Issue | 저장소 및 Webhooks 쓰기 권한이 있는 액세스 토큰; KIKO가 저장소 Webhook을 자동 구성하며 콜백 URL `POST /api/triggers/github/{trigger_id}`도 제품이 생성 | `X-Hub-Signature-256` 검증 + 속도 제한 + **`issues.opened`만 처리하며 Pull Request 이벤트는 구독하지 않음** |

**자동 GitHub Issue 구독**: GitHub Issue 트리거를 선택하고 저장소(`owner/repo` 또는 GitHub URL)와 해당 저장소의 Webhooks 쓰기 권한이 있는 액세스 토큰을 입력하세요. [Fine-grained PAT 생성](https://github.com/settings/personal-access-tokens/new) 페이지에서 저장소를 선택하고 Repository permissions 아래의 Webhooks를 Read and write로 설정합니다. KIKO는 공개 HTTPS URL을 사용해 Issues webhook을 구성하며 새로 열린 이슈만 처리합니다. 토큰은 설정에만 사용되고 저장되지 않으며, 코드 액세스에는 별도로 권한이 부여된 GitHub 역량 패키지가 필요합니다. 설정에 실패하면 트리거는 일시 중지 상태로 유지됩니다. 동일한 트리거를 편집하고 토큰을 다시 입력하여 재시도하세요.

> [!TIP]
> **콜백 URL은 트리거 페이지에서 생성된 주소를 사용하세요**: 일반 이벤트 Webhook은 `POST /api/triggers/events/{trigger_id}`, GitHub Issue 자동 구독은 `POST /api/triggers/github/{trigger_id}`를 사용합니다. 직접 조합하거나 다른 경로로 바꾸지 말고 트리거 페이지에 표시된 콜백 URL을 복사하세요. GitHub Issue 트리거는 새 Issue(`issues.opened`)만 구독하며 Pull Request, push, 댓글 이벤트는 수신하지 않습니다.

> [!TIP]
> **GitLab 서명 모드**: 새로 생성된 GitLab 서명 트리거는 기본적으로 **일시 중지** 상태로 시작되므로, 관리자가 콜백 URL을 복사해 GitLab Signing Token을 설정한 뒤 클릭 한 번으로 트리거를 활성화할 수 있습니다.

## 대상 알림 그룹의 안전한 확인

결과를 수신할 그룹 채팅을 선택할 때, UI는 서명된 커서로 보호되는 페이지네이션 엔드포인트를 통해 후보 목록을 불러옵니다(직원이 속한 Web 그룹 및 신뢰할 수 있는 관찰된 IM 그룹 포함; Feishu(Lark)는 5분 후보 TTL과 함께 실시간 참여 그룹 조회도 명시적으로 지원).

- 후보 그룹을 선택하면 서버가 내부 `conversation_id`를 확인하여 반환하며, 프론트엔드는 **서드파티 그룹 ID를 직접 조합하지 않습니다**;
- 이름이 동일한 그룹은 잘못된 채팅방으로 전송되는 것을 방지하기 위해 채널 배지, 후보 ID, 관찰 출처를 함께 표시합니다;
- 관리자가 Web 그룹을 알림 대상으로 설정하기 위해 해당 그룹의 멤버일 필요는 없으며, 설정하더라도 해당 그룹의 메시지를 읽을 권한이 부여되지는 않습니다.

## 최소 권한 부여 체크리스트

자동화 트리거를 활성화하기 전에 다음 네 가지 사항을 점검하세요:

1. **CapabilityPackage 트리거 범위**: 직원의 **역량 패키지 및 권한 부여**에서 해당 `trigger_id`에 꼭 필요한 도구에만 액세스를 허용합니다(예: 무인 쓰기 작업은 비활성화하고 읽기 전용 조회만 허용).
2. **TaskSpace 비즈니스 키**: 같은 주 또는 같은 달 내의 예약 실행이 하나의 작업 디렉터리를 재사용해야 한다면, 이에 맞는 달력 주기 비즈니스 키를 선택하세요.
3. **고위험 단계에 대한 사람 승인**: 자동화 작업이 외부 메시지를 발송하거나 가격을 변경하거나 프로덕션 설정을 수정할 수 있는 경우, 역할 지침에서 먼저 [휴먼 인 더 루프 승인](/ko/docs/human-in-the-loop/)을 요청하도록 지정하세요.
4. **수락, 실행 및 전달 상태 분리**: 트리거 로그는 **이벤트 수락**, **작업 실행 상태**, **그룹 전달 수신 확인**을 독립적으로 추적합니다. 일시적인 네트워크 오류로 그룹 전달이 실패하더라도 작업 센터에서 전체 산출물을 다운로드할 수 있습니다.
