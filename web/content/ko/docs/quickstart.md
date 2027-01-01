---
title: "5분 빠른 시작 (클라우드 및 Docker 셀프 호스팅)"
seoTitle: "빠른 시작: 5분 만에 KIKO 엔터프라이즈 AI 직원 플랫폼 시작하기"
description: "KIKO Cloud에서 KIKO(KIKONOW, kikoteam.com)를 시작하거나 Docker Compose와 ./start.sh를 사용하여 로컬에서 완전한 셀프 호스팅 스택을 실행하세요."
directAnswer: "kikoteam.com/register에서 KIKO Cloud를 시작하여 3개의 대화형 샌드박스를 즉시 체험하거나, github.com/unrealm-ai/kikonow를 클론하고 Docker Compose v2로 ./start.sh를 실행하여 몇 분 만에 http://localhost:18080에서 전체 로컬 인스턴스를 시작할 수 있습니다."
category: getting-started
order: 2
updatedAt: "2026-12-06"
publishedAt: "2026-12-06"
translationKey: quickstart
tags: ["빠른 시작", "Docker", "셀프 호스팅", "MCP"]
keywords: ["KIKO 빠른 시작", "KIKONOW 설치", "셀프 호스팅 AI 직원", "오픈소스 AI 동료 Docker"]
related:
  - /ko/docs/overview/
  - /ko/blog/enterprise-ai-employee-platform-guide/
steps:
  - name: "클라우드 선택 또는 오픈소스 저장소 클론"
    text: "운영 부담 없는 클라우드 사용을 위해 https://www.kikoteam.com/register 에서 가입하거나, git clone https://github.com/unrealm-ai/kikonow.git 을 실행한 후 ./start.sh 를 실행하세요."
  - name: "초기 관리자 계정 생성"
    text: "http://localhost:18080 에서 이메일과 비밀번호로 가입하세요. 최초로 로그인에 성공한 계정이 자동으로 플랫폼 관리자가 됩니다."
  - name: "LLM 엔드포인트 설정 및 프로브"
    text: "리소스 > 모델에서 Chat Completions, OpenAI Responses 또는 Anthropic Messages 프로토콜을 사용해 모델을 추가하고, 연결 테스트를 실행한 후 저장하세요."
  - name: "템플릿에서 AI 직원 인스턴스화"
    text: "AI 직원 마켓플레이스를 열고 엄선된 템플릿을 선택한 뒤 3단계 마법사(역할 설정, 모델 및 연동, 확인)를 완료하세요."
  - name: "병렬 백그라운드 작업 위임"
    text: "대화 워크벤치에서 다단계 작업을 전송하세요. 작업이 다운로드 가능한 산출물을 생성하는 동안 포그라운드에서 계속 채팅할 수 있습니다."
faq:
  - q: "로컬 Docker 셀프 호스팅을 위한 사전 요구 사항은 무엇인가요?"
    a: "macOS 13.3+ 또는 Linux(Ubuntu 22.04+ / Debian 11+), Git, Docker Engine 및 Docker Compose v2가 필요하며, 최소 2 CPU 코어, 4 GB RAM, 10 GB의 여유 디스크 공간이 요구됩니다."
  - q: "로컬 테스트를 위해 SMTP 메일 서버가 필요한가요?"
    a: "아니요. 새로 배포한 셀프 호스팅 환경에서는 SMTP 없이도 이메일 + 비밀번호 직접 가입(8~72 UTF-8 바이트)을 허용합니다. 나중에 플랫폼 관리에서 선택적으로 SMTP를 설정하고 테스트할 수 있습니다."
  - q: "KIKO는 어떤 LLM API 프로토콜을 지원하나요?"
    a: "KIKO는 Chat Completions(OpenAI, DeepSeek, Qwen, vLLM, Ollama 호환), OpenAI Responses API 및 Anthropic Messages API를 지원합니다."
---

**관리형 KIKO Cloud**(설정 불필요) 또는 **오픈소스 로컬 Docker** 중 하나를 선택해 약 5분 만에 첫 번째 **KIKO(KIKONOW, `kikoteam.com`)** 백그라운드 작업을 실행해 보세요.

## 옵션 1: KIKO Cloud (운영 부담 없음)

1. [https://www.kikoteam.com/register](/register?lang=ko)에서 회원가입합니다.
2. **AI 직원 마켓플레이스**를 열고 **3개의 내장 샘플 샌드박스**를 체험해 보세요:
   - 병렬 고객 불만 분류
   - 회의 후 실행 항목 후속 조치
   - 자율 결제 알림 장애 해결
3. 또는 엄선된 공식 템플릿을 선택하고 **템플릿으로 생성**을 클릭하여 실제 팀원을 바로 시작하세요.

## 옵션 2: Docker Compose를 이용한 로컬 셀프 호스팅

### 1. 사전 요구 사항

- macOS 13.3+ 또는 Linux(Ubuntu 22.04+ / Debian 11+ 권장)
- Git, **Docker Engine**, **Docker Compose v2**
- 최소 **2 vCPU, 4 GB RAM, 10 GB 디스크**

### 2. 클론 및 시작

```sh
git clone https://github.com/unrealm-ai/kikonow.git
cd kikonow
./start.sh
```

첫 실행 시 `./start.sh`는 `0600` 권한의 `.env` 시크릿(`KIKO_AUTH_SECRET`, DB 자격 증명)을 생성하고, 컨테이너를 빌드하며, PostgreSQL 18.7을 시작하고, `event-hub`를 통해 마이그레이션을 적용한 뒤, `template-catalog`를 실행하여 **7개의 내장 역할 템플릿, 15개의 공식 Skill, 3개의 CLI 플러그인 및 공식 MCP 플러그인**을 시드하고 `agent-engine`을 실행합니다.

준비가 완료되면 다음 주소를 여세요:

```text
http://localhost:18080
```

> [!IMPORTANT]
> **가장 먼저 가입하고 로그인한 계정**이 인스턴스 플랫폼 관리자(`is_platform_admin`)로 초기화됩니다. 저장된 모델 및 플러그인 자격 증명이 `KIKO_AUTH_SECRET`으로 암호화되므로 초기화 이후에는 절대 함부로 순환하지 마세요.

### 3. 모델 프로필 추가

1. **리소스 > 모델**로 이동하여 **모델 추가**를 클릭합니다.
2. 프로토콜(`Chat Completions`, `Responses` 또는 `Anthropic Messages`)을 선택하고 Base URL, Model ID 및 API Key를 입력합니다.
3. **연결 테스트**를 클릭합니다. KIKO는 백엔드에서 엔드포인트를 프로브하며 저장하기 전에 텍스트 프로브 통과 영수증을 요구합니다.

### 4. 프로덕션 배포 참고 사항

Nginx, Caddy 또는 Kubernetes Ingress 뒤의 프로덕션 환경으로 이전할 때는 HTTPS를 통해 `backend:8080`만 노출하고 프록시 레이어에서 **내부 경로**(`/api/internal/v1/` 및 내부 `/mcp/*` 엔드포인트)를 **차단**하세요. 전체 저장소 가이드는 [docs/deployment.md](https://github.com/unrealm-ai/kikonow/blob/main/docs/deployment.md) 또는 [셀프 호스팅 및 프로덕션 배포 가이드](/ko/docs/self-hosted-deployment/)를 참조하세요.
