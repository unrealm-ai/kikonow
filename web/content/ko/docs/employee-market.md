---
title: "AI 직원 마켓플레이스 및 공식 템플릿"
seoTitle: "AI 직원 마켓플레이스: 공식 역할 템플릿 및 커스텀 사양"
description: "KIKO(KIKONOW, kikoteam.com) AI 직원 마켓플레이스의 공식 엄선 템플릿(오픈소스 기본 내장 역할 7종 + 클라우드 이커머스 역할 4종), 카테고리/산업 필터, 12개 필드의 커스텀 템플릿 사양을 살펴보세요."
directAnswer: "KIKO(KIKONOW, kikoteam.com) AI 직원 마켓플레이스는 공식 템플릿과 워크스페이스 템플릿을 모두 제공합니다. 오픈소스 저장소는 7개의 핵심 역할 템플릿을 기본 제공하며, KIKO Cloud는 이를 11개의 공식 엄선 템플릿(이커머스 디자이너, 운영 엔지니어, 그로스 엔지니어, 고객지원 스페셜리스트 추가)으로 확장해 모두 3단계 마법사로 바로 실행할 수 있습니다."
category: marketplace
order: 1
updatedAt: "2026-12-11"
publishedAt: "2026-12-06"
translationKey: employee-market
tags: ["AI 직원 마켓플레이스", "역할 템플릿", "이커머스 AI 직원", "템플릿 사양"]
keywords: ["AI 직원 템플릿", "디지털 워커 역할", "AI 비즈니스 데이터 분석가", "AI 엔지니어링 딜리버리 어시스턴트", "이커머스 AI 직원"]
related:
  - /ko/docs/quickstart/
  - /ko/docs/skills-and-mcp/
  - /ko/blog/ai-employee-workflow-cases/
faq:
  - q: "오픈소스 셀프 호스팅 에디션에는 7개의 템플릿이 포함된 반면 KIKO Cloud에는 11개가 있는 이유는 무엇인가요?"
    a: "오픈소스 template-catalog는 기본적으로 7개의 범용 산업 기반 템플릿을 시드합니다. 호스팅된 kikoteam.com 마켓플레이스는 버티컬 역할 템플릿을 지속적으로 인큐베이팅하여 게시하며, 2026년 12월 4개의 공식 이커머스 템플릿을 추가해 총 11개가 되었습니다."
  - q: "템플릿으로 AI 직원을 생성한 후 지침과 도구를 커스터마이즈할 수 있나요?"
    a: "네. 생성 중에는 사전 설정된 CapabilityPackage가 읽기 전용으로 미리 보기 되며 새 직원에 깔끔하게 복제됩니다. 이후에는 직원이 템플릿과 분리되므로 워크스페이스 소유자와 관리자가 언제든지 역할 지침을 수정하고, 모델을 교체하며, CapabilityPackage를 추가하거나 제거하고, IM 채널을 바인딩할 수 있습니다."
  - q: "잘 튜닝된 AI 직원을 다른 워크스페이스 멤버와 공유하려면 어떻게 해야 하나요?"
    a: "AI 직원 마켓플레이스 > 워크스페이스 템플릿을 열어 검증된 직원을 표준화된 템플릿({{parameter}} 자리 표시자 포함)으로 패키징하세요. 템플릿 사본에는 비공개 외부 계정 자격 증명이나 채널 신원 매핑이 절대 포함되지 않아 안전하게 재사용할 수 있습니다."
---

**AI 직원 마켓플레이스**는 **KIKO(KIKONOW, `kikoteam.com`)**에 로그인한 후 표시되는 기본 랜딩 페이지입니다. 검증된 운영 SOP를 클릭 한 번으로 재사용 가능한 템플릿으로 전환하여 팀이 처음부터 프롬프트를 작성하고 도구를 연결할 필요가 없도록 합니다.

템플릿은 2단계 **산업별 역할 포커스** 분류 체계(6개 핵심 산업: `E-Commerce`, `Software Dev`, `Content & Marketing`, `Enterprise Services`, `Finance & Research`, `General Office` 및 3개 확장 산업: `Manufacturing`, `Healthcare`, `Education`, 예: `E-Commerce - Visual Design`, `E-Commerce - Operations`, `Software Dev - Full-Stack Engineer`)와 3개 차원(`Capabilities`, `Collaboration`, `Tools & Readiness`, 게시 시 최소 2개 차원에 걸쳐 템플릿당 2~5개 태그, 차원 내 OR 및 차원 간 AND 적용)을 아우르는 **제어된 다차원 태그 라이브러리**로 구성됩니다.

## 1. 7개 핵심 공식 템플릿 (클라우드 + 오픈소스 기본 내장)

| 역할명 | 산업 - 포커스 | 핵심 책임 | 주요 산출물 | 대표 사전 설정 역량 |
| :--- | :--- | :--- | :--- | :--- |
| **비즈니스 데이터 분석가** | E-Commerce - Growth & Analytics | Excel 병합, 수식 검증, 결제 대조 및 편집 가능한 비즈니스 브리핑 | SKU별 분석, KPI 요약, 오전 스탠드업 핵심 정리 | `Excel Merge & Formula Check` (`minimax-xlsx`), `Ledger Reconciliation` (`reconciliation`) |
| **시장 브리핑 분석가** | Finance & Research - Market Briefings | 최신 거래일의 실시간 데이터를 기반으로 A주 지수 및 관심 종목 브리핑 작성 | 거래일, 타임스탬프 및 데이터 출처가 포함된 브리핑 | `A-Share Market Close Brief` (`market-close`), `A-Share Quick Quote`, `10jqka A-Share Market Data` |
| **회의 후속 조치 스페셜리스트** | General Office - Meeting & Collaboration | 회의록/할 일에서 결정 사항, 마감일, 담당자를 원문 인용과 함께 추출 | 결정 로그, 실행 항목 표, 미할당 작업 | 핵심 딜리버리 CapabilityPackage |
| **콘텐츠 운영 에디터** | Content & Marketing - Content Operations | 공개 출처 기반 경쟁사 비교, WeChat/WeCom/이메일 초안 및 숏폼 영상 편집 | 그룹 공지, WeChat 소개글, 카피 변형본, MP4 컷 편집 | `Multi-Channel Content Draft` (`draft-content`), `Competitive & Industry Brief` (`competitive-brief`), `Video Editing & Assembly` (`video-editing`) |
| **고객 후속 조치 어시스턴트** | Enterprise Services - Sales & Follow-up | 고객사 후속 브리핑 준비, 정체된 거래 식별 및 방문 경로 계획 | 고객 카드, 초안 메시지, 미확인 검증 항목 | `Fxiaoke CRM`, `Amap` (Gaode Maps) |
| **사용자 피드백 분석가** | Software Dev - Product & Research | 지원 로그에서 반복 이슈를 종합하고 해결된 사례를 표준 FAQ로 전환 | 근거 표, 클러스터링된 주제, 인터뷰 가이드 | `User Feedback Synthesis` (`synthesize-research`), `Support FAQ Authoring` (`kb-article`) |
| **엔지니어링 딜리버리 어시스턴트** | Software Dev - Release & Delivery | Diff 및 테스트 결과를 바탕으로 PR 리뷰, 리스크 목록 및 주간 릴리스 보고서 생성 | 변경 요약, 테스트 커버리지 표, 인계 체크리스트 | `GitHub PR Review` (`code-review`), `GitHub`, `Weekly Status & Risk Report` (`status-report`) |

## 2. 4개 이커머스 공식 템플릿 (KIKO Cloud 제공)

`2026-12-06`부터 공식 `kikoteam.com` 클라우드 마켓플레이스에 명시적인 휴먼 인 더 루프 승인 경계가 내장된 4개의 리테일 이커머스 전용 역할이 추가되었습니다:

| ID | 역할명 | 산업 - 포커스 | 핵심 책임 및 산출물 | 주요 휴먼 인 더 루프(HITL) 경계 |
| :--- | :--- | :--- | :--- | :--- |
| `EC-01` | **이커머스 디자이너** | E-Commerce - Visual Design | 제품 대표/라이프스타일 이미지 시각 제작, 리터칭, 모델 의상 교체 및 이커머스 MP4 숏폼 영상 | 대량 이미지 생성(4장 이상) 또는 영상 생성 전 이미지 수/영상 길이 및 예상 크레딧 확인 필요 |
| `EC-02` | **이커머스 운영 엔지니어** | E-Commerce - Operations | 표준화된 상품 등록 시트(Excel/CSV) 작성 및 스토어 전체 카탈로그 감사(깨진 링크, 누락된 이미지, 가격 이상, 금지어, 중복 SKU); 원격 MCP를 통한 스토어프론트 연동 지원 | **실시간 게시, 가격 변경, 대량 재고 수정 및 판매 중지는 사람 승인 필요; 기본값은 초안 저장** |
| `EC-03` | **이커머스 그로스 엔지니어** | E-Commerce - Growth & Analytics | 경쟁사 비교 매트릭스, 주력 SKU 스코어카드, GMV/전환 퍼널/ROI 재계산 통합 문서(Excel) 및 회고 PPT 덱 | 가격 조정, 광고 예산 변경 및 제품 출시 결정은 운영 리드 승인 필요 |
| `EC-04` | **이커머스 고객지원 스페셜리스트** | E-Commerce - Customer Support | 사전 판매 응답 초안, 병렬 티켓 분류 시트, 클레임 완화 답변, 복잡한 건의 담당자 에스컬레이션 및 FAQ 큐레이션; 네이티브 IM 및 원격 티켓팅 MCP 지원 | **환불, 재배송, 현금 보상, 주소/주문 수정 및 정책 외 약속은 사람 승인 필요** |

> [!TIP]
> `EC-02`(이커머스 운영 엔지니어)와 `EC-04`(이커머스 고객지원 스페셜리스트)는 표준화된 스프레드시트, 초안 및 지식 기반을 사용하여 L1 수준에서 즉시 작동합니다. 특정 스토어프론트(예: Shopify, Youzan, Douyin Shop)나 커스텀 OMS/티켓팅 시스템에 직접 연결하려면 **리소스 > 플러그인**에서 원격 HTTPS MCP 서버를 연결하세요.

## 3. 3단계 마법사 및 커스텀 템플릿 사양

모든 템플릿에서 AI 직원을 인스턴스화하는 데는 **역할 설정(이름, 미션, 파라미터) > 모델 및 연동 > 생성 확인**의 세 단계만 거치면 됩니다.

**워크스페이스 템플릿**에서 재사용 가능한 템플릿을 작성할 때 표준 템플릿은 **12개의 구조화된 필드**를 정의합니다:

1. 역할명
2. 역할 요약
3. 주 산업
4. 역할 포커스(하위 카테고리)
5. 다차원 태그(게시 시 최소 2개 차원에 걸쳐 2~5개 태그)
6. 대상 사용자
7. 주요 산출물
8. 역할 지침(`{{parameter}}` 템플릿 변수 지원)
9. 역할 파라미터
10. 사전 설정 역량(CapabilityPackages)
11. 모델 및 연동 요구 사항
12. 샘플 프롬프트 및 산출물(선택 사항)

> [!IMPORTANT]
> **템플릿에는 민감한 자격 증명이 절대 포함되지 않습니다**: 워크스페이스 템플릿과 공식 템플릿 모두 CapabilityPackage 구조와 도구 범위 선언만 저장하며, 원본 직원의 외부 계정 토큰이나 IM 그룹 허용 목록은 절대 저장하지 않습니다. 템플릿 복제 후 대상 워크스페이스 관리자가 자격 증명 인증과 그룹 선택을 완료합니다.
