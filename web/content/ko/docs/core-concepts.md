---
title: "핵심 개념 및 객체 모델"
seoTitle: "핵심 개념: Agent, CapabilityPackage, Conversation, Task 및 TaskSpace"
description: "KIKO(KIKONOW, kikoteam.com)의 핵심 도메인 객체인 Agent, CapabilityPackage, Skill, MCP 플러그인, Conversation, Task, WorkItem, TaskSpace에 대한 체계적인 가이드입니다."
directAnswer: "KIKO(KIKONOW, kikoteam.com)에서 AI 직원(Agent)은 느슨한 도구를 직접 바인딩하지 않고, 시나리오별 권한이 부여된 Skill과 MCP 플러그인을 묶고 버전을 고정한 CapabilityPackage를 연결합니다. 런타임에는 하나의 포그라운드 Conversation이 여러 격리된 백그라운드 Task를 병렬로 위임하며, 직원 간 인계는 WorkItem과 TaskSpace를 통해 이루어집니다."
category: getting-started
order: 3
updatedAt: "2026-12-06"
publishedAt: "2026-12-06"
translationKey: core-concepts
tags: ["핵심 개념", "아키텍처", "CapabilityPackage", "TaskSpace"]
keywords: ["KIKO 핵심 개념", "AI 직원 아키텍처", "CapabilityPackage", "TaskSpace", "WorkItem"]
related:
  - /ko/docs/overview/
  - /ko/docs/skills-and-mcp/
  - /ko/docs/human-in-the-loop/
faq:
  - q: "포그라운드 Conversation을 중지하면 실행 중인 백그라운드 Task도 함께 중지되나요?"
    a: "아니요. 메인 Conversation과 각 백그라운드 Task는 별도의 격리된 Session에서 실행됩니다. 포그라운드 채팅을 중지해도 활성 백그라운드 작업은 중단되지 않으며, 작업을 중지하거나 보관해도 해당 작업에만 영향을 미칩니다."
  - q: "KIKO가 직원에게 도구를 직접 켜고 끄는 대신 CapabilityPackage를 도입한 이유는 무엇인가요?"
    a: "CapabilityPackage는 버전 안정성과 최소 권한 접근 제어를 동시에 해결합니다. 패키지에 추가된 Skill과 MCP 정의는 불변 버전에 고정되어 업스트림 수정으로 인해 프로덕션 역할이 조용히 깨지는 것을 방지하며, 각 패키지는 DM, 그룹 채팅, 트리거 전반에서 누가 도구 하위 집합을 호출할 수 있는지 독립적으로 범위를 지정합니다."
  - q: "AI 직원의 Web DM에 '새 채팅' 버튼이 없는 이유는 무엇인가요?"
    a: "KIKO에서는 각 (워크스페이스, 멤버, AI 직원) 조합이 하나의 영구적인 Web DM Conversation을 공유하여 실제 동료와 지속적인 업무 관계를 유지하는 방식과 동일하게 동작합니다. 여러 단계가 필요한 긴 작업은 추적 및 보관이 가능한 개별 백그라운드 Task로 분리됩니다."
---

**KIKO(KIKONOW, `kikoteam.com`)**의 **8가지 핵심 객체**를 이해하면 명확한 역할 경계, 최소 권한 도구 접근, 감사 가능한 인계를 갖춘 실제 부서처럼 AI 디지털 워커를 구성할 수 있습니다.

## 1. 구성 레이어: AI 직원 정의하기

```mermaid
flowchart LR
    Agent["AI 직원 (Agent)"] --> Model["모델 설정 (ModelProfile)"]
    Agent --> Prompt["역할 지침 (systemPrompt)"]
    Agent --> Scope["직원 수준 사용 범위"]
    Agent --> PkgA["CapabilityPackage A (예: 일일 보고서)"]
    Agent --> PkgB["CapabilityPackage B (예: 릴리스 운영)"]

    PkgA --> Skill1["Skill (버전 고정 디렉터리)"]
    PkgA --> Plugin1["MCP 플러그인 + 허용 도구 하위 집합"]
    PkgA --> PkgScope["시나리오 범위: DM / 그룹 / 트리거"]

    Agent --> Auth["플러그인 계정 인증 (PluginAuth)"]
    Plugin1 -.->|"패키지 간 공유 계정"| Auth
```

| 객체 | 설명 | 주요 특징 |
| :--- | :--- | :--- |
| **Workspace** | 조직 및 데이터 격리 경계 | 3가지 멤버 역할(`owner` / `admin` / `member`); 모델, 직원, 작업 및 템플릿 소유 |
| **Agent (AI 직원)** | 역할 기반 협업 팀원 | 이름, 아바타, 역할 지침, 모델 참조 및 채널 바인딩 보유; 저장할 때마다 추적 가능한 `config_version` 증가 |
| **ModelProfile** | 워크스페이스 공유 LLM 엔드포인트 | `Chat Completions`, `Responses`, `Anthropic Messages` 지원; 저장 전 라이브 프로브 통과 영수증 필요 |
| **CapabilityPackage** | 역량 및 권한 부여의 원자적 단위 | 버전이 고정된 Skill과 MCP 도구 하위 집합을 독립적인 **DM / 그룹 채팅 / 트리거** 범위와 함께 묶음 |
| **Skill** | 표준화된 SOP 디렉터리 | `SKILL.md`를 진입점으로 사용하며 선택적으로 `scripts/`, `templates/`, `references/` 포함; 불변 버전으로 저장 |
| **MCP Plugin** | 외부 비즈니스 시스템 커넥터 | 원격 HTTP/HTTPS MCP를 통해 연결; `none`, API Key/Bearer, OAuth 2.0 지원 |

> [!NOTE]
> **공유 계정, 독립적인 도구 범위**: 동일한 AI 직원의 두 CapabilityPackage가 모두 GitHub MCP 플러그인을 연결한 경우, 하나의 계정 자격 증명(`PluginAuth`)을 재사용하면서도 패키지 A는 읽기 전용 PR 조회만 허용하고 패키지 B는 지정된 릴리스 그룹 내에서 Issue 생성을 허용할 수 있습니다.

## 2. 런타임 레이어: 병렬 대화 및 작업

| 객체 | 설명 | 수명 주기 경계 |
| :--- | :--- | :--- |
| **Conversation** | 직원과의 연속적인 채팅 스레드 | 워크스페이스, 멤버, 직원당 하나의 고정 Web DM; 그룹 채팅과 Feishu(Lark) 스레드는 격리된 컨텍스트 유지 |
| **Task** | 독립적인 다단계 백그라운드 단위 | 자체 `Session`에 바인딩됨; 진행 카드, 후속 입력, 중지, 보관 및 불변 산출물 다운로드 지원 |
| **HumanRequest** | 휴먼 인 더 루프 승인 게이트 | 작업을 `requires_action` 상태로 전환하고 안전하게 일시 중지; 승인자가 응답하면 **원래 Task/Session에서 제자리 재개** |
| **WorkItem** | 직원 간 인계 티켓 | 목표, 진행 메모, 승인된 고정 파일을 `Assignment`로 패키징하여 하위 직원에게 전달 — **비공개 세션이나 자격 증명은 공유하지 않음** |
| **TaskSpace** | 비즈니스 키로 격리된 작업 디렉터리 | 명시적 `Grant` 권한을 통해 동일한 비즈니스 키 워크스페이스 내에서 어떤 AI 직원이 작업을 실행할 수 있는지 제어 |

## 3. 실시간 스트림 및 상태 시맨틱

KIKO 프론트엔드는 신뢰할 수 있는 동일 출처 **SSE(Server-Sent Events)** 스트림을 구독하고 메시지 및 도구 스냅샷을 엄격한 시퀀스 순서로 병합하며, 오해를 방지하는 세 가지 원칙을 따릅니다:

1. **수락 ≠ 완료**: Webhook 트리거 수락, 중지 명령 발행 또는 단일 `Turn` 종료는 절대 비즈니스 작업 완료로 표시되지 않습니다;
2. **실행 결과 ≠ 채널 전달**: 백그라운드 작업이 보고서 생성을 완료했으나 IM 그룹 게시가 일시적으로 실패한 경우, 두 상태가 별도로 표시되며 산출물은 작업 센터에서 계속 다운로드할 수 있습니다;
3. **설정 저장 ≠ 연결 온라인**: 채널 카드는 **설정 저장됨**, **자격 증명 확인됨**, **연결 온라인**, 그리고 가장 최근의 실제 송수신 타임스탬프를 독립적으로 표시합니다.
