---
title: "변경 로그"
seoTitle: "변경 로그: KIKO (kikoteam.com) 릴리스 및 제품 마일스톤"
description: "KIKO(KIKONOW, kikoteam.com)의 최근 핵심 제품 업데이트, 공식 MCP 플러그인 및 AI 직원 마켓플레이스 템플릿 릴리스, 문서/블로그 인프라 업데이트를 확인하세요."
directAnswer: "이 페이지에는 공식 문서 및 블로그 출시, 4개의 엄선된 이커머스 역할 템플릿, WeChat 공식 계정 초안 플러그인, 통합 작업 및 협업 센터, 관리형 모델 크레딧 등 KIKO(KIKONOW, kikoteam.com)의 공개 릴리스 마일스톤이 최신순으로 정리되어 있습니다."
category: deployment
order: 3
updatedAt: "2026-12-06"
publishedAt: "2026-12-06"
translationKey: changelog
tags: ["변경 로그", "릴리스", "제품 업데이트"]
keywords: ["KIKO 변경 로그", "KIKONOW 릴리스 노트", "AI 직원 업데이트"]
related:
  - /ko/docs/overview/
  - /ko/docs/employee-market/
  - /ko/docs/skills-and-mcp/
faq:
  - q: "세부적인 소스 코드 커밋 이력은 어디에서 확인할 수 있나요?"
    a: "전체 오픈소스 커밋 이력과 릴리스 노트는 https://github.com/unrealm-ai/kikonow 에 호스팅되어 있습니다. 기능 요청과 버그 제보는 GitHub Issues를 통해 환영합니다."
---

이 페이지는 워크스페이스 사용자와 셀프 호스팅 운영자를 위해 **KIKO(KIKONOW, `kikoteam.com`)**의 주요 마일스톤을 추적합니다. 커밋 단위의 소스 변경 사항은 [GitHub 저장소 이력](https://github.com/unrealm-ai/kikonow)을 참조하세요.

## 2026-12

- **공개 문서 센터 및 블로그 출시 (`/docs/`, `/blog/`, `/en/docs/`, `/en/blog/`)**
  - 빠른 시작, 핵심 개념, 템플릿 마켓플레이스, IM 장시간 연결, Skills/MCP, 휴먼 인 더 루프 거버넌스, 프로덕션 배포를 다루는 제로 JS 의존성 정적 사전 렌더링 문서 및 블로그 사이트 출시;
  - 모든 공개 페이지에 일반 텍스트 `.md` 미러, 표준 JSON-LD(`TechArticle`, `HowTo`, `BlogPosting`, `FAQPage`, `BreadcrumbList`), `hreflang` 링크, RSS 2.0 피드, 자동 업데이트되는 `sitemap.xml`, `llms.txt`, `llms-full.txt` 자동 발행.
- **SEO / GEO / AEO 기술 기반 구축**
  - `robots.txt`, 소셜 Open Graph 카드(`1200×630`), 통합 엔티티 중의성 해소 스키마 추가; 백엔드에서 Soft 404 응답을 제거하여 알 수 없는 경로가 실제 HTTP `404`를 반환하도록 개선.
- **KIKO Cloud 마켓플레이스에 이커머스 공식 템플릿 4종 신규 출시 (7개에서 11개로 확대)**
  - `EC-01 이커머스 디자이너`, `EC-02 이커머스 운영 엔지니어`, `EC-03 이커머스 그로스 엔지니어`, `EC-04 이커머스 고객지원 스페셜리스트` 공개(각각 명확한 산출물 및 내장 HITL 승인 경계 포함).
- **WeChat 공식 계정 초안 플러그인 및 외부 에이전트 MCP**
  - 공식 플러그인 카탈로그에 WeChat 공식 계정 초안함 연동 추가(CapabilityPackage당 다중 계정 바인딩 및 프라이빗 소셜 계정 통합 관리 지원);
  - 외부 에이전트용 워크스페이스 MCP 액세스 엔드포인트 추가;
  - 대화 작업 카드에 실시간 하위 세션 활동 표시 기능 추가.

## 2026-11

- **작업 및 협업 센터 업그레이드 (2026-11-20)**
  - 왼쪽 **작업** 내비게이션을 **작업 기록**, **WorkItem 보드**, **승인 대기**, **TaskSpace**의 4개 뷰로 통합; 지정된 승인자 또는 원본 작업에 대한 읽기 권한이 있는 멤버만 전체 세부 정보를 보고 답변을 제출할 수 있도록 사람 승인 접근 격리 강화.
- **AI 직원 마켓플레이스 및 공식 모델 크레딧 (2026-11-18)**
  - 기본 워크스페이스 진입점으로 **AI 직원 마켓플레이스** 출시(공식 엄선 템플릿 및 워크스페이스 템플릿 전반에 걸쳐 3단계 생성 마법사 지원);
  - 플랫폼 호스팅 모델 프록시(`modelproxy`) 및 통합 크레딧 과금 도입;
  - 통합 멤버/그룹 선택기(`PlatformIdentityPicker`), 통합 직원 사용 설정(`usage-config`), TaskSpace 디렉터리 권한 부여, 자동화 트리거의 안전한 대상 그룹 확인 구현 완료.
- **고정 Web DM 및 신뢰할 수 있는 SSE 이벤트 스트림 (2026-11-17)**
  - 순서가 보장된 메시지 및 도구 스냅샷 병합을 포함한 시퀀스 번호 기반의 신뢰할 수 있는 SSE 스트림 재개 기능 출시(백그라운드 작업 실행 중 논블로킹 포그라운드 채팅 가능), 6가지 작업 위임 카드 유형 및 안전한 Markdown 렌더링 제공.
