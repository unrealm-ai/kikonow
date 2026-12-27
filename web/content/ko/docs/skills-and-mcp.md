---
title: "역량 패키지, Skills, CLI 및 MCP 플러그인"
seoTitle: "Skills 및 플러그인 가이드 (15개 Skills, 3개 CLI 및 12개 MCP 플러그인)"
description: "KIKO(KIKONOW, kikoteam.com)의 15개 내장 Skills, 3개 CLI 플러그인 및 12개 공식 MCP 플러그인(WeChat 공식 계정, Feishu Docs, DingTalk To-Do, Fxiaoke CRM, GitHub 포함)과 가져오기 방법 및 커스텀 원격 HTTPS MCP 연동을 살펴보세요."
directAnswer: "KIKO(KIKONOW, kikoteam.com)는 15개의 공식 Skills, 3개의 CLI 플러그인 및 12개의 공식 MCP 플러그인을 즉시 사용할 수 있도록 제공하며, ZIP, 공개 GitHub 저장소 또는 Markdown을 통한 커스텀 Skill 가져오기와 모든 원격 HTTPS MCP 서버(none, API Key/Bearer 또는 OAuth 2.0) 연결을 지원합니다. 모든 자산은 AI 직원에게 할당되기 전에 CapabilityPackage 내부에 버전이 고정됩니다."
category: capabilities
order: 1
updatedAt: "2026-12-22"
publishedAt: "2026-12-06"
translationKey: skills-and-mcp
tags: ["MCP", "Skill", "CapabilityPackage", "Feishu MCP", "Fxiaoke CRM", "GitHub"]
keywords: ["MCP 플러그인", "Feishu MCP", "DingTalk MCP", "Fxiaoke CRM MCP", "Skill 패키지", "KIKO 플러그인"]
related:
  - /ko/docs/core-concepts/
  - /ko/docs/employee-market/
  - /ko/docs/security-governance/
faq:
  - q: "KIKO를 사내에 자체 구축한 커스텀 MCP 서버에 연결할 수 있나요?"
    a: "네. 리소스 > 플러그인을 열고 플러그인 추가를 클릭한 뒤 원격 HTTP/HTTPS MCP 엔드포인트와 인증 방식을 입력하세요. 셀프 호스팅 배포에서는 플랫폼 관리 > 연동에서 사설 네트워크 서브넷을 명시적으로 허용할 수 있으며, 루프백 및 링크-로컬 주소는 영구적으로 차단됩니다."
  - q: "Skill을 업데이트하면 실행 중인 작업의 동작이 갑자기 바뀌나요?"
    a: "아니요. Skill을 게시하면 항상 불변 버전 디렉터리가 생성됩니다. 연결된 CapabilityPackage는 바인딩된 버전에 고정된 상태를 유지하므로 과거 및 진행 중인 세션은 원래 스냅샷을 유지합니다. 관리자가 패키지를 명시적으로 업그레이드하고 저장한 후에만 향후 작업에 새 버전이 적용됩니다."
  - q: "MCP 플러그인 자격 증명을 워크스페이스 전체에서 공유하거나 AI 직원별로 격리할 수 있나요?"
    a: "둘 다 지원됩니다. KIKO는 워크스페이스 공유 연결과 직원 전용 계정을 제공합니다. 자격 증명은 암호화 저장 전에 실시간 initialize 및 tools/list 프로브를 통해 검증되며 저장 후에는 절대 평문으로 다시 표시되지 않습니다."
---

**KIKO(KIKONOW, `kikoteam.com`)**에서 **Skill**은 작업을 *어떻게* 수행해야 하는지(표준, 체크리스트 및 스크립트)를 정의하고, **MCP 플러그인**은 *어떤 외부 시스템*에 연결할 수 있는지를 제공하며, **CapabilityPackage**는 두 가지를 불변 버전에 고정하고 AI 직원에게 시나리오 범위가 지정된 액세스 권한을 부여합니다.

## 1. 15개의 내장 공식 Skills

각 Skill은 최상위 `SKILL.md` 파일을 중심으로 구성되며 선택적으로 `scripts/`(Python, Bash 등), `templates/` 및 `references/`를 포함하는 표준 디렉터리입니다:

| 슬러그 | 공식 이름 | 카테고리 | 주요 산출물 및 활용 사례 |
| :--- | :--- | :--- | :--- |
| `status-report` | Weekly Status & Risk Report | 협업 | 진행 상황, 리스크, 차단 요소 및 다음 주 계획을 다루는 구조화된 주간 보고서 |
| `minimax-xlsx` | Excel Merge & Formula Check | 시장 및 데이터 | 다중 시트 병합, 열 정렬, 수식 검증 및 운영 보고서 |
| `reconciliation` | Ledger Reconciliation | 시장 및 데이터 | 두 명세서나 원장을 교차 검증하여 차이 항목 및 요약 출력 |
| `market-close` | A-Share Market Close Brief | 시장 및 데이터 | 실시간 지수 및 종목 시세를 기반으로 작성된 타임스탬프 포함 장 마감 리뷰 |
| `synthesize-research` | User Feedback Synthesis | 리서치 | 인터뷰, 티켓 또는 리뷰에서 반복적인 페인 포인트를 추출하고 요구 사항을 클러스터링 |
| `competitive-brief` | Competitive & Industry Brief | 리서치 | 제품 포지셔닝, 기능 변화 및 공개 시장 동향 비교 |
| `tavily-search` | Tavily Web Search & Verification | 리서치 | 다중 출처 공개 웹 조회 및 교차 출처 사실 검증 |
| `kb-article` | Support FAQ Authoring | 영업 및 서비스 | 일회성 Q&A와 트러블슈팅 로그를 표준화된 지식 기반 문서로 전환 |
| `draft-content` | Multi-Channel Content Draft | 콘텐츠 운영 | WeChat 공식 계정, 커뮤니티, WeCom 또는 이메일용 게시물 및 메시지 초안 작성 |
| `pptx-generator` | Presentation PPT Builder | 콘텐츠 운영 | 구조화되고 편집 가능한 슬라이드 덱 생성 |
| `video-editing` | Video Editing & Assembly | 콘텐츠 운영 | 업로드된 영상, 이미지 및 오디오(파일당 32 MiB 제한)를 잘라내어 다운로드 가능한 MP4로 결합 |
| `ffmpeg-media` | Media inspection and conversion | 콘텐츠 | ffprobe로 스트림을 검사하고 FFmpeg로 트랜스코딩 |
| `github-files` | GitHub repository files | 엔지니어링 | gh로 파일을 읽고 프로젝트에 저장 |
| `feishu-bot` | Feishu app operations | 오피스 | 커스텀 앱으로 요청을 미리 보고 전송 |
| `code-review` | GitHub PR Review | 엔지니어링 | 엣지 케이스, 결함 및 컨벤션 준수 여부를 확인하기 위해 Diff 검사 |

### 역량 패키지에서 CLI 활성화

직원의 패키지에 공식 CLI 플러그인을 추가하여 일치하는 Skill을 포함하세요. Skill만 할당하면 지침만 제공됩니다. 명령은 샌드박스 프로젝트 디렉터리에서 실행되며 파이프와 상대 경로를 지원합니다.

- **FFmpeg**는 계정이 필요하지 않습니다. 직원에게 영상의 길이와 오디오 스트림을 확인해 달라고 요청하세요.
- **GitHub CLI**는 직원 전용 GitHub.com 개인 액세스 토큰을 사용합니다. 네이티브 git과 gh는 해당 PAT를 공유하므로 대상 저장소에서 필요한 Contents, Issues 및 Pull requests 권한만 부여하세요. GitHub MCP는 별도의 플러그인으로 유지됩니다.
- **Feishu CLI**는 커스텀 앱의 App ID와 App Secret을 사용합니다. 플랫폼이 해당 앱의 테넌트 토큰을 발급받습니다. 앱에 필요한 권한과 문서 액세스 권한을 부여하세요. 직원에게 Feishu 채널 바인딩도 있는 경우 `lark-cli`는 활성 패키지에 할당된 앱을 사용하며, 해당 턴에서는 채널 프록시 부여가 생략됩니다.

여러 패키지가 동일한 Skill 버전을 참조할 수 있습니다. 서로 다른 두 Skill이 기술적 이름을 공유하거나 두 패키지가 동일한 Skill의 서로 다른 버전을 고정하는 경우, 직원의 활성화된 패키지에서 충돌하는 참조를 제거하거나 버전을 일치시키세요.

**신뢰할 수 있는 환경에서만 사용하세요.** 기본적으로 새 Bash 프로세스와 그 스크립트 및 하위 프로세스는 부여된 모든 CLI 토큰을 읽을 수 있습니다. 필수 자격 증명이 하나라도 누락되면 명령이 시작되지 않습니다. 로컬 작업의 경우 직원에게 `bash_start`에서 `without_cli_credentials=true`를 설정하여 해당 프로세스에 대한 토큰 발급을 건너뛰도록 요청하세요. 이렇게 하면 기존 로그인 파일은 그대로 유지됩니다. 연결을 해제하면 향후 발급이 차단됩니다. 노출된 토큰은 공급자 측에서 폐기하거나 순환하세요.

### 커스텀 Skills를 가져오는 4가지 방법

**리소스 > Skills**에서 워크스페이스 관리자는 다음 방법으로 Skill을 추가할 수 있습니다:

1. **ZIP 아카이브 업로드**: 전체 디렉터리 구조(`SKILL.md`, `scripts/`, `templates/`, `references/`)를 그대로 보존합니다;
2. **공개 GitHub 저장소 가져오기**: 저장소 URL, 브랜치/태그(`ref`) 및 하위 디렉터리를 지정해 검증하고 불변 스냅샷을 가져옵니다;
3. **Markdown 파일 가져오기**: 가벼운 단일 파일 `SKILL.md` SOP에 적합합니다;
4. **인라인 에디터**: 브라우저 내부에서 직접 작성하고 반복 수정합니다.

## 2. 12개의 공식 MCP 플러그인 및 커스텀 확장

**리소스 > 플러그인**에서 내장 공식 플러그인은 무인증 그룹과 계정 연결 그룹으로 나뉩니다:

| 그룹 | 공식 플러그인 | 주요 연동 기능 |
| :--- | :--- | :--- |
| **무인증 (2)** | `A-Share Quick Quote`, `Exa Public Web Search` | API 키 없이 즉시 사용 가능 — CapabilityPackage에 연결하고 접근 범위만 지정 |
| **오피스 및 협업 (3)** | `Feishu Docs`, `DingTalk To-Do`, `Tencent Meeting Transcripts` | 문서 및 위키 읽기/쓰기, 회의록 가져오기, 플랫폼 간 실행 항목 동기화 |
| **비즈니스 및 엔지니어링 (4)** | `Fxiaoke CRM`, `GitHub`, `WeChat Official Account`, `Amap` (Gaode Maps) | 거래/고객사 추적, PR/Issue 워크플로우, WeChat 초안함 관리, 방문 경로 계획 |
| **데이터 및 검색 (3)** | `10jqka A-Share Market Data`, `Zhipu Web Search`, `Tavily Web Search` | 심층 시장 데이터 조회 및 다중 엔진 실시간 웹 검증 |

> [!TIP]
> **플랫폼 기본 멀티모달 역량 (KIKO Cloud 선택 사항)**: 위의 Skills 및 MCP 플러그인과 함께, KIKO Cloud에는 기본 제공되는 **공식 텍스트-이미지 생성** 및 **공식 텍스트-비디오 생성** 역량이 포함되어 있습니다. 실행 시간이 길거나 크레딧 소모가 큰 멀티모달 작업의 경우, 대량 생성 전에 스토리보드와 예상 크레딧 비용을 제시해 사람 승인을 받도록 역할 지침을 구성하세요.

### 원격 HTTPS MCP 서버의 인증 모드

| 인증 모드 | 사용 시기 |
| :--- | :--- |
| `none` | 인증이 필요 없는 공개 읽기 전용 엔드포인트 또는 제어된 내부 엔드포인트 |
| `api_key` / `bearer` | 워크스페이스 공유 연결 또는 직원 전용 계정 지원; 자격 증명은 저장 시 암호화되며 런타임에 `backend`가 주입 |
| `oauth` (OAuth 2.0) | 자동 토큰 갱신과 함께 직원 상세 페이지에서 직접 브라우저 기반 OAuth 인증 수행(예: GitHub) |

## 3. AI 직원에게 리소스 할당하기

1. 대상 직원의 **역량 패키지 및 권한 부여** 탭을 열고 CapabilityPackage를 생성하거나 편집합니다(패키지 외부에는 느슨한 도구를 직접 연결할 수 없습니다).
2. 필요한 Skills(자동으로 최신 버전에 고정됨)와 MCP 플러그인을 선택한 다음, 꼭 필요한 **최소 도구 하위 집합**만 체크합니다.
3. **DM**, **그룹 채팅**, **트리거** 컨텍스트별로 별도의 허용 목록과 거부 목록을 설정합니다(**거부 우선**).
4. 저장하면 새 대화와 작업에 즉시 적용됩니다. 플러그인 계정을 폐기하면 이를 참조하는 모든 CapabilityPackage에 영향을 미치지만, 관리자는 패키지 자체를 계속 편집하거나 비활성화할 수 있습니다.
