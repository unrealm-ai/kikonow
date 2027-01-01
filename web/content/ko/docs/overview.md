---
title: "플랫폼 개요: KIKO (kikoteam.com)란 무엇인가요?"
seoTitle: "KIKO 개요: 오픈소스 엔터프라이즈 AI 직원 클라우드 플랫폼"
description: "KIKO(KIKONOW, kikoteam.com)가 무엇인지, 단일 사용자 AI 채팅 어시스턴트 및 기존 GUI RPA와 어떻게 다른지, 그리고 클라우드 SaaS 및 셀프 호스팅 아키텍처를 알아보세요."
directAnswer: "KIKO(KIKONOW, kikoteam.com)는 Unrealm AI가 구축한 오픈소스 엔터프라이즈 AI 직원(AI 디지털 워커) 플랫폼입니다. 팀은 Web, Feishu(Lark), DingTalk, WeCom 전반에서 버전이 관리되는 Skill 및 MCP 연동과 함께 역할 기반 AI 직원을 구성하여, 병렬 백그라운드 작업과 휴먼 인 더 루프 승인 거버넌스를 결합할 수 있습니다."
category: getting-started
order: 1
updatedAt: "2026-12-06"
publishedAt: "2026-12-06"
translationKey: overview
tags: ["개요", "AI 직원", "디지털 워커", "오픈소스", "MCP"]
keywords: ["KIKO", "KIKONOW", "엔터프라이즈 AI 직원 플랫폼", "AI 디지털 워커", "MCP", "휴먼 인 더 루프"]
related:
  - /ko/docs/quickstart/
  - /ko/blog/enterprise-ai-employee-platform-guide/
faq:
  - q: "KIKO(kikoteam.com)는 일반 AI 채팅 어시스턴트와 어떻게 다른가요?"
    a: "일반 채팅 어시스턴트는 격리된 브라우저 탭에서 개인 Q&A를 수행하는 데 최적화되어 있습니다. KIKO는 팀 운영을 위해 설계되었습니다. 각 AI 직원은 명확한 역할, 버전이 고정된 Skill 및 MCP 플러그인, IM 그룹 채팅에서의 지속적인 상주, 병렬 백그라운드 작업 실행, 그리고 전용 휴먼 인 더 루프 승인함을 갖추고 있습니다."
  - q: "KIKO는 오픈소스인가요, 아니면 클라우드 호스팅인가요?"
    a: "둘 다입니다. 관리형 KIKO Cloud(https://www.kikoteam.com/)에서 즉시 시작하거나, Apache-2.0 with Conditions 라이선스 하에 GitHub(https://github.com/unrealm-ai/kikonow)에서 전체 코드베이스를 셀프 호스팅할 수 있습니다."
  - q: "KIKO는 화장품 브랜드 KIKO MILANO나 kikoteam.com.br과 관련이 있나요?"
    a: "아니요. KIKO / KIKONOW(kikoteam.com)는 Unrealm AI가 만든 엔터프라이즈 AI 직원 소프트웨어 플랫폼이며 화장품 브랜드 KIKO MILANO, KIKO라는 이름의 서드파티 버추얼 아바타 또는 kikoteam.com.br과 전혀 관련이 없습니다."
---

**KIKO(KIKONOW, `https://www.kikoteam.com/`)**는 **Unrealm AI**가 개발한 오픈소스 **엔터프라이즈 AI 직원**(차세대 **AI 디지털 워커**) 플랫폼입니다. 비즈니스 SOP, Skill 및 MCP 도구를 거버넌스가 적용된 역할 기반 팀원으로 전환함으로써 일회성 개인 LLM 채팅과 경직된 레거시 RPA 스크립트 사이의 간극을 메웁니다.

## 핵심 설계 원칙

| 원칙 | 해결하는 조직의 문제 | 플랫폼 기능 |
| :--- | :--- | :--- |
| **구조화된 역할** | 팀 전체에 축적되지 않는 취약한 개인 프롬프트 | 역할 기반 **AI 직원 마켓플레이스**, 불변 버전 관리 **Skills (`SKILL.md`)**, 및 **역량 패키지(Capability Packages)** |
| **병렬 협업** | 막히는 채팅 스레드와 단절된 IM 도구 | 포그라운드 채팅 + 병렬 백그라운드 **Tasks**, **Feishu(Lark), DingTalk, WeCom**의 활성 장시간 연결, 예약 Cron 및 Webhook 트리거 |
| **엔터프라이즈 거버넌스** | 승인 없는 쓰기 작업, 자격 증명 유출 또는 설정 드리프트에 대한 우려 | 네이티브 **휴먼 인 더 루프** 승인함(`requires_action`), 시나리오별 권한 부여(DM / 그룹 / 트리거), 암호화된 비노출 자격 증명 및 WorkItem 인계 |

## 아키텍처 한눈에 보기

KIKO Cloud와 셀프 호스팅 에디션 모두 **PostgreSQL 18+** 기반의 3-컨테이너 토폴로지로 실행됩니다:

- **`backend` (Go + Vue 3 정적 번들)**: 인증(HttpOnly Cookie + CSRF), 서버 측 권한 부여, 모델 프록시, 암호화된 시크릿 저장소 및 정적 문서/블로그 자산을 처리하는 단일 공개 HTTP/SSE 진입점.
- **`event-hub` (PostgreSQL Advisory Lock 기반 액티브-스탠바이)**: 자동 스키마 마이그레이션을 실행하고, 아웃바운드 장시간 IM 연결(Feishu WebSocket, DingTalk Stream, WeCom 장시간 봇 프로토콜)을 유지하며, 주기당 1회 Cron 트리거를 보장합니다.
- **`agent-engine` (수평 확장 가능)**: 격리된 포그라운드 대화 및 백그라운드 작업 세션을 실행하고, 버전이 고정된 Skill을 로드하며, 권한이 부여된 MCP 도구를 호출하고, 다운로드 가능한 산출물을 게시합니다.

> [!TIP]
> `event-hub`가 Feishu, DingTalk, WeCom으로 **아웃바운드** 장시간 연결을 열기 때문에, 기업 방화벽 뒤에 있는 셀프 호스팅 배포 환경에서도 IM 채널용 인바운드 Webhook 포트를 노출할 **필요가 없습니다**.

## 솔직한 적용 범위 및 경계

- **적합한 환경**: Web, Feishu/Lark, DingTalk, WeCom, GitHub, CRM, 클라우드 문서 및 커스텀 HTTPS MCP 서버를 결합하여 논블로킹 백그라운드 실행과 명시적인 사람 승인 게이트가 필요한 다중 도구 팀.
- **주요 대상이 아닌 환경**: API가 전혀 없어 픽셀/GUI 화면 클릭 자동화가 필요한 레거시 데스크톱 C/S 애플리케이션 — 이러한 엔드포인트에는 전용 RPA 도구를 KIKO와 함께 사용하세요.

## 다음 단계

- [빠른 시작 가이드](/ko/docs/quickstart/)로 5분 만에 배포해 보세요.
- [2026 엔터프라이즈 AI 직원 플랫폼 구매 가이드](/ko/blog/enterprise-ai-employee-platform-guide/)를 읽어보세요.
- [/ko/docs/](/ko/docs/)에서 전체 한국어 문서 색인(템플릿, IM 채널, Skills/MCP, 트리거, 보안 및 프로덕션 배포를 다루는 12개 가이드)을 살펴보세요.
