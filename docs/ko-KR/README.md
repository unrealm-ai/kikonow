<h1 align="center">
  <a href="https://www.kikoteam.com/?lang=ko"><img src="../../web/public/brand/mark.svg" alt="KIKO" height="40" valign="middle" /></a>&nbsp; KIKONOW
</h1>

<p align="center">
  오픈소스 기반 셀프 호스팅 가능한 엔터프라이즈 AI 직원 플랫폼: 클라우드 샌드박스 하네스 실행, 장기 실행 태스크의 능동적 추적, ERP·CRM·사내 메신저(IM) 원클릭 연동을 지원합니다.
</p>

<p align="center">
  <a href="https://github.com/unrealm-ai/kikonow/stargazers"><img src="https://img.shields.io/github/stars/unrealm-ai/kikonow?style=flat&amp;label=%E2%98%85&amp;color=159F73" alt="GitHub Stars" /></a>
  <a href="https://github.com/unrealm-ai/kikonow/actions/workflows/images.yml"><img src="https://img.shields.io/github/actions/workflow/status/unrealm-ai/kikonow/images.yml?style=flat&amp;label=images&amp;logo=githubactions&amp;logoColor=white" alt="Container Images CI" /></a>
  <a href="../../LICENSE"><img src="https://img.shields.io/badge/license-Apache_2.0_with_Conditions-159F73?style=flat" alt="License: Apache 2.0 with Conditions" /></a>
  <a href="../../backend/go.mod"><img src="https://img.shields.io/badge/Go-1.27+-00ADD8?style=flat&amp;logo=go&amp;logoColor=white" alt="Go 1.27+" /></a>
  <a href="../../web/package.json"><img src="https://img.shields.io/badge/Vue-3.5-4FC08D?style=flat&amp;logo=vuedotjs&amp;logoColor=white" alt="Vue 3.5" /></a>
  <img src="https://img.shields.io/badge/macOS%20%7C%20Linux%20%7C%20Docker-24292F?style=flat" alt="지원 플랫폼: macOS, Linux, Docker" />
</p>

<p align="center">
  <a href="../../README.md">English</a> ·
  <a href="../zh-CN/README.md">简体中文</a> ·
  <a href="../zh-TW/README.md">繁體中文</a> ·
  <a href="../ja-JP/README.md">日本語</a> ·
  <b>한국어</b> ·
  <a href="../ar-SA/README.md">العربية</a> ·
  <a href="../vi-VN/README.md">Tiếng Việt</a>
</p>

<p align="center">
  <a href="https://www.kikoteam.com/?lang=ko">클라우드 체험</a> ·
  <a href="#빠른-시작">빠른 시작</a> ·
  <a href="https://www.kikoteam.com/ko/templates/">템플릿</a> ·
  <a href="https://www.kikoteam.com/ko/docs/">문서</a> ·
  <a href="../deployment.md">배포 가이드</a> ·
  <a href="https://github.com/unrealm-ai/kikonow/issues">Issues</a>
</p>

<p align="center">
  <img src="../assets/readme/preview-carousel-en.webp" alt="KIKONOW 미리보기: 통합 위임 홈, 클라우드 샌드박스 워크벤치, 장기 태스크 승인, AI 직원 마켓, 엔터프라이즈 MCP 플러그인, 채널별 권한 패키지, 멀티 IM 연동" width="100%" />
</p>


## 주요 기능

| 기능 | 개요 | 문서 |
| --- | --- | --- |
| **클라우드 하네스 샌드박스** | 엔터프라이즈급 하네스 격리로 안전하고 신뢰할 수 있으며, 개인 업무용 PC 없이 클라우드에서 24시간 상시 실행 | [핵심 개념](https://www.kikoteam.com/ko/docs/core-concepts/) · [실행 모드](../../sandbox-runner/docs/execution-modes.md) |
| **다양한 내장 하네스** | Pi, Codex, Claude Code, AGY, WorkBuddy 등 주요 하네스 엔진을 기본 내장 지원 | [내장 하네스](../../agent-engine/docs/builtin-claude-code.md) · [Skills &amp; MCP](https://www.kikoteam.com/ko/docs/skills-and-mcp/) |
| **장기 태스크 능동 추적** | 태스크 카드 인수인계와 후속 추적을 통해 여러 날, 여러 담당자, 다중 시스템에 걸친 업무를 완료까지 추진 | [Human-in-the-Loop](https://www.kikoteam.com/ko/docs/human-in-the-loop/) · [협업 가이드](../guides/channels-and-collaboration.md) |
| **멀티 IM 엔터프라이즈 연동** | Feishu(Lark), DingTalk, WeCom 등 사내 메신저를 상시 연결(Long-lived connection)로 연동하여 1:1·그룹·그룹 간 협업 지원 | [IM 채널](https://www.kikoteam.com/ko/docs/im-channels/) · [채널 가이드](../guides/channels-and-collaboration.md) |
| **즉시 도입 가능한 산업 솔루션** | 경영 분석, 콘텐츠 운영, 영업 팔로업, 엔지니어링 딜리버리, 이커머스 등 직무별 템플릿 제공 | [템플릿](https://www.kikoteam.com/ko/templates/) · [역량 가이드](../guides/employees-and-capabilities.md) |
| **접점별 권한 및 도구 경계 제어** | 1:1 대화, 그룹 채팅, 트리거 접점별로 AI 직원의 역량 패키지를 분리 제어하고 전체 실행 이력을 리플레이 | [보안 및 거버넌스](https://www.kikoteam.com/ko/docs/security-governance/) · [SECURITY.md](../../SECURITY.md) |



## 빠른 시작

### 방법 1: 로컬 실행 (macOS / Linux)

```bash
git clone https://github.com/unrealm-ai/kikonow.git
cd kikonow
./start.sh
```

### 방법 2: 서버 배포

```bash
./start.sh --host
```

<details>
<summary>주요 <code>./start.sh</code> 명령어, 배포 상세 및 GHCR 이미지 목록</summary>

| 명령어 | 설명 |
| --- | --- |
| `./start.sh` / `./start.sh up` | 검증된 최신 릴리스 이미지를 받아 실행 |
| `./start.sh --version v1.2.3` | 특정 릴리스 태그 또는 전체 Git SHA 고정 실행 |
| `./start.sh --host` | 서버 모드로 실행 (수동 관리자 가입, Podman 샌드박스) |
| `./start.sh up --build` | 개발용으로 소스에서 로컬 이미지 직접 빌드 |
| `./start.sh status` | 컨테이너 상태 및 헬스 체크 확인 |
| `./start.sh logs` | 종료 코드, OOM 상태, 재시작 횟수, 오류 분류 및 서비스 로그 확인 |
| `./start.sh down` | 컨테이너 중지 (데이터베이스 볼륨과 `~/.kiko` 데이터 디렉터리는 유지) |

**멀티 아키텍처 GHCR 이미지 (`linux/amd64` + `linux/arm64`):**

| 이미지 | 구성 내용 |
| --- | --- |
| `ghcr.io/unrealm-ai/kikonow/backend` | 백엔드 서비스 및 내장 Web 프론트엔드 정적 자산 |
| `ghcr.io/unrealm-ai/kikonow/event-hub` | Event Hub 서비스 및 내장 PostgreSQL 마이그레이션 |
| `ghcr.io/unrealm-ai/kikonow/agent-engine` | Agent Engine, Pi / Codex / Claude Code 런타임, 관리형 `kiko` CLI, 루트리스 Podman 및 Sandbox Runner |
| `ghcr.io/unrealm-ai/kikonow/sandbox` | Podman 모드용 독립 Sandbox Runner 및 builtin-mcp 이미지 |
| `ghcr.io/unrealm-ai/kikonow/xhs-runtime` | 선택적 Xiaohongshu 런타임 이미지 (필요 시 기동) |

릴리스 태깅 규칙 상세: [docs/spec/tagged-multiarch-release.md](../spec/tagged-multiarch-release.md).

</details>

---

## 시스템 아키텍처
![KIKONOW 시스템 아키텍처 다이어그램](../architecture/assets/architecture-en.png)

> 추가 설계 문서: [아키텍처 개요](../architecture/README.md) · [도메인 모델](../architecture/domain-model.md) · [대화 라이프사이클](../architecture/conversation-lifecycle.md) · [기능 현황 및 로드맵](../README.md#功能状态)

---

## 커뮤니티 및 지원

- **링크**: [kikoteam.com](https://www.kikoteam.com/?lang=ko) · [온라인 문서](https://www.kikoteam.com/ko/docs/) · [블로그](https://www.kikoteam.com/ko/blog/) · [저장소 문서 색인](../README.md) · [엔젤 엔터프라이즈 프로그램](https://www.kikoteam.com/ko/angel/)
- **피드백**: 버그 제보나 기능 제안은 **[GitHub Issues](https://github.com/unrealm-ai/kikonow/issues)** 에 등록해 주세요.
- **사용자 그룹**: 아래 QR 코드를 WeChat 또는 WeCom으로 스캔해 **KIKONOW 공식 사용자 그룹 1** 에 참여하세요 (셀프 호스팅 환경에서는 **플랫폼 관리 > 사이트 설정**에서 그룹 QR 코드와 연락처를 직접 변경할 수 있습니다).

<details>
<summary>KIKONOW 공식 사용자 그룹 QR 코드 보기</summary>

<p align="center">
  <img src="../../web/public/brand/community-group-qr.jpg" alt="KIKONOW 공식 사용자 그룹 1 (WeChat 또는 WeCom으로 스캔)" width="260" />
</p>

</details>

<a href="https://github.com/unrealm-ai/kikonow/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=unrealm-ai/kikonow" alt="KIKONOW 기여자" />
</a>

<p align="center">
  <a href="https://star-history.com/#unrealm-ai/kikonow&Date">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=unrealm-ai/kikonow&type=Date&theme=dark" />
      <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=unrealm-ai/kikonow&type=Date" />
      <img alt="Star History 차트" src="https://api.star-history.com/svg?repos=unrealm-ai/kikonow&type=Date" width="840" />
    </picture>
  </a>
</p>

## 라이선스

**[KIKO 오픈소스 라이선스 (Apache License 2.0 with Additional Commercial Conditions)](../../LICENSE)** 로 배포됩니다. 개인 학습·연구, 기업 내부 셀프 호스팅, 단일 고객 내부용 프라이빗 구축은 허용됩니다. 본 프로젝트 또는 파생물을 멀티테넌트 SaaS / 매니지드 클라우드 서비스로 운영하거나 `KIKO` (`KIKONOW`) 브랜드 및 저작권 표시를 제거·변경하려면 서면 승인이 필요합니다. 서드파티 라이선스 고지는 [NOTICE](../../NOTICE) 를 참고하세요.
