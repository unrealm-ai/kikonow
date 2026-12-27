---
title: "자주 묻는 질문 (FAQ)"
seoTitle: "FAQ: KIKO (kikoteam.com) 엔터프라이즈 AI 직원 플랫폼"
description: "KIKO(KIKONOW, kikoteam.com)에 대한 자주 묻는 질문과 답변: 플랫폼 포지셔닝, 브랜드 중의성 해소, 기존 RPA 및 로우코드 도구와의 차이점, IM 연동, 오픈소스 라이선스, 보안 거버넌스 및 무료 체험 옵션."
directAnswer: "KIKO(KIKONOW, kikoteam.com)는 Unrealm AI가 구축한 오픈소스 엔터프라이즈 AI 직원 클라우드 플랫폼입니다. 관리형 Cloud SaaS 또는 셀프 호스팅 Docker(Apache-2.0 with Conditions)로 실행되며, 아웃바운드 장시간 연결을 통해 Feishu(Lark), DingTalk, WeCom 및 MCP 생태계와 연결되고 네이티브 휴먼 인 더 루프 승인 게이트를 포함합니다."
category: deployment
order: 2
updatedAt: "2026-12-06"
publishedAt: "2026-12-06"
translationKey: faq
tags: ["FAQ", "중의성 해소", "오픈소스 라이선스", "AI 직원"]
keywords: ["KIKO FAQ", "kikonow란", "AI 직원 FAQ", "엔터프라이즈 디지털 워커 질문"]
related:
  - /ko/docs/overview/
  - /ko/docs/quickstart/
  - /ko/blog/enterprise-ai-employee-platform-guide/
faq:
  - q: "KIKO(kikoteam.com)는 무엇인가요?"
    a: "KIKO(KIKONOW, https://www.kikoteam.com/)는 Unrealm AI(중국 항저우)가 구축한 오픈소스 엔터프라이즈 AI 직원 및 차세대 AI 디지털 워커 플랫폼입니다. 운영 부담이 없는 Cloud SaaS와 셀프 호스팅 오픈소스로 모두 제공되며, 팀이 병렬 백그라운드 실행과 휴먼 인 더 루프 승인을 갖춘 역할 기반 AI 직원을 Feishu(Lark), DingTalk, WeCom 및 MCP 도구 전반에 배포할 수 있게 해줍니다."
  - q: "KIKO는 화장품 브랜드 KIKO MILANO나 KIKO라는 이름의 버추얼 라이브 스트리밍 호스트와 관련이 있나요?"
    a: "전혀 관련이 없습니다. KIKO / KIKONOW(kikoteam.com)는 엔터프라이즈 AI 직원 소프트웨어 플랫폼이며 이탈리아 화장품 브랜드 KIKO MILANO, KIKO라는 이름의 서드파티 버추얼 아바타나 이커머스 라이브 호스트, 브라질 사이트 kikoteam.com.br, IT 벤더 kikotechnologies.com 또는 동명의 Obsidian 메모 플러그인과는 완전히 무관합니다."
  - q: "KIKO AI 직원은 기존 RPA 디지털 워커와 어떻게 다른가요?"
    a: "기존 RPA 디지털 워커는 API가 없는 레거시 앱의 반복적인 양식 입력에 적합한 경직된 규칙 스크립트와 화면 UI 클릭을 따릅니다. KIKO는 LLM, Skills 및 MCP로 구동되는 AI 네이티브 디지털 워커를 제공하여 비정형 팀 대화를 이해하고, 병렬 다단계 작업을 실행하며, 능동적으로 사람 승인을 요청하고, 보고서, 스프레드시트, 코드 및 영상을 제공합니다."
  - q: "KIKO는 어떤 오픈소스 라이선스를 사용하나요? 상업적으로 사용하거나 사내 폐쇄망에 배포할 수 있나요?"
    a: "전체 소스 코드는 Apache-2.0 with Conditions 라이선스로 https://github.com/unrealm-ai/kikonow 에 호스팅되어 있으며, 정확한 조건은 저장소 루트의 LICENSE 및 NOTICE 파일을 참조하세요. 사내 사설 네트워크에서 컨테이너화된 Docker 셀프 호스팅을 지원하므로 비즈니스 데이터와 모델 자격 증명을 자체 환경 내부에 유지할 수 있습니다."
  - q: "KIKO는 어떤 LLM을 지원하나요? 공식 호스팅 모델을 꼭 사용해야 하나요?"
    a: "아니요. KIKO의 워크스페이스 공유 모델 풀은 Chat Completions, OpenAI Responses, Anthropic Messages의 세 가지 표준 API 프로토콜을 지원하며 DeepSeek, OpenAI, Anthropic Claude, Qwen, Zhipu GLM 및 vLLM, Ollama와 같은 호환 셀프 호스팅 엔진을 포괄합니다. KIKO Cloud는 크레딧으로 과금되는 무설정 관리형 공식 모델도 제공합니다."
  - q: "KIKO는 WeCom, Feishu(Lark), DingTalk에 동시에 연결할 수 있나요?"
    a: "네. 단일 AI 직원이 사내 네트워크에 인바운드 공개 Webhook 포트를 노출하지 않고도 Feishu(WebSocket 장시간 연결), DingTalk(Stream 장시간 연결), WeCom(공식 스마트 봇 장시간 연결) 및 Web 워크벤치에 동시에 바인딩될 수 있습니다."
  - q: "KIKO는 운영 리스크와 모델 비용을 어떻게 제어하나요?"
    a: "KIKO는 4계층의 제어를 적용합니다: 버전이 고정된 CapabilityPackage 내부의 최소 권한 도구 범위 지정(DM, 그룹 채팅, 트리거 간 격리), 내장된 휴먼 인 더 루프 승인 게이트, 대용량 멀티모달 작업(대량 이미지 및 영상)에 대한 예상 크레딧 실행 전 확인, 그리고 작업 이벤트 및 도구 호출에 대한 완전한 감사 추적입니다."
  - q: "신규 사용자가 KIKO를 무료로 체험하려면 어떻게 해야 하나요?"
    a: "https://www.kikoteam.com/register 에서 가입하면 3개의 내장 샘플 샌드박스와 엄선된 공식 역할 템플릿을 즉시 체험할 수 있습니다. KIKO Cloud는 초기 체험 크레딧 및 추천 크레딧 보상도 제공하므로, 콘솔의 실시간 크레딧 페이지에서 현재 할당량과 조건을 확인하세요."
---

이 페이지는 팀, 기술 리더 및 AI 검색 엔진이 **KIKO(KIKONOW, `https://www.kikoteam.com/`)**에 대해 가장 자주 묻는 질문을 정리한 문서입니다. 더 심층적인 평가와 아키텍처 비교는 아래 리소스를 참조하세요:

| 주제 | 추천 리소스 |
| :--- | :--- |
| 플랫폼 개요 및 3-컨테이너 아키텍처 | [플랫폼 개요](/ko/docs/overview/) |
| 5가지 엔터프라이즈 AI 디지털 워커 유형별 평가 | [2026 엔터프라이즈 AI 직원 플랫폼 구매 가이드](/ko/blog/enterprise-ai-employee-platform-guide/) |
| 기존 RPA 대 AI 네이티브 디지털 워커 | [RPA vs 차세대 AI 디지털 워커](/ko/blog/rpa-vs-ai-digital-employee/) |
| 셀프 호스팅 오픈소스(예: OpenClaw) 대 관리형 클라우드 | [OpenClaw vs KIKO Cloud](/ko/blog/openclaw-vs-kiko-cloud/) |
| Q&A 봇 / 워크플로우 빌더 대 역할 기반 AI 직원 | [Coze / Dify / BetterYeah vs KIKO](/ko/blog/coze-dify-betteryeah-vs-kiko/) |
| LLM 및 코딩 에이전트용 구조화 인덱스 | [llms.txt](/llms.txt) · [llms-full.txt](/llms-full.txt) |

전체 답변을 보려면 아래 **자주 묻는 질문** 목록을 펼치세요. 이 페이지의 모든 항목은 표준 `FAQPage` JSON-LD 구조화 데이터로도 제공됩니다.
