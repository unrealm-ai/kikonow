---
title: "셀프 호스팅 및 프로덕션 배포 가이드"
seoTitle: "셀프 호스팅 및 프로덕션 배포 가이드 (Docker / Nginx / 환경 변수)"
description: "KIKO(KIKONOW, kikoteam.com) 셀프 호스팅을 위한 프로덕션 배포 레퍼런스: 3-컨테이너 토폴로지, 필수 Nginx 내부 경로 차단, 핵심 환경 변수, 롤링 업그레이드 및 백업 체크리스트."
directAnswer: "프로덕션 KIKO(KIKONOW, kikoteam.com) 배포는 세 개의 컨테이너 이미지(backend, event-hub, agent-engine)와 PostgreSQL 18+를 실행합니다. backend:8080을 가리키는 단 하나의 HTTPS 도메인만 노출하고, 리버스 프록시에서 /api/internal/v1/ 및 6개의 모든 내부 /mcp/* 경로를 HTTP 403으로 차단하며, 베어러 토큰 유출을 방지하기 위해 /tasks/의 액세스 로그를 비활성화하세요."
category: deployment
order: 1
updatedAt: "2026-12-06"
publishedAt: "2026-12-06"
translationKey: self-hosted-deployment
tags: ["셀프 호스팅", "배포", "Docker", "Nginx", "PostgreSQL"]
keywords: ["KIKO 배포", "오픈소스 AI 직원 셀프 호스팅", "프라이빗 배포 디지털 워커", "KIKONOW Docker"]
related:
  - /ko/docs/quickstart/
  - /ko/docs/security-governance/
  - /ko/blog/openclaw-vs-kiko-cloud/
faq:
  - q: "세 가지 서비스 중 여러 복제본으로 수평 확장이 가능한 서비스는 무엇인가요?"
    a: "backend(상태 비저장 HTTP/SSE 및 정적 Web 자산)와 agent-engine(세션 실행; 각 인스턴스에 고유하고 안정적인 KIKO_ENGINE_HOST_ID 할당) 모두 여러 복제본으로 수평 확장할 수 있습니다. event-hub는 전역 액티브-스탠바이 모델을 사용하므로 핫 스탠바이 인스턴스를 실행할 수 있으며 PostgreSQL Advisory Lock이 자동으로 활성 리더를 선출합니다."
  - q: "S3 호환 객체 스토리지를 활성화해도 공유 로컬 볼륨이 여전히 필요한가요?"
    a: "네. S3(KIKO_STORAGE_S3_*를 통해 활성화)는 불변 Skill 자산과 고정된 산출물 파일 버전을 저장합니다. 샌드박스 작업 디렉터리와 네이티브 세션 이력에는 여전히 POSIX 파일 시스템이 필요하므로, 다중 복제본 프로덕션 배포에서는 backend와 agent-engine에 대해 /mnt/kikonow에 동일한 잠금 지원 영구 볼륨을 마운트해야 합니다."
  - q: "새 버전으로 업그레이드할 때 권장되는 순서는 무엇인가요?"
    a: "먼저 PostgreSQL, .env 및 영구 볼륨을 백업하세요. 기존 event-hub를 정상 중지(Advisory Lock 해제)하고 새 버전을 시작하여 SQL 마이그레이션을 자동으로 적용합니다. 다음으로 일회성 backend sync-catalog 작업을 실행해 내장 카탈로그 항목을 새로 고칩니다. 마지막으로 backend와 agent-engine을 롤링 업데이트합니다(최소 90초의 stop_grace_period 사용)."
---

이 가이드는 전용 서버 또는 사내 사설 네트워크의 프로덕션 환경에 **KIKO(KIKONOW, `kikoteam.com`)**를 배포하는 엔지니어링 및 운영 팀을 위해 [docs/deployment.md](https://github.com/unrealm-ai/kikonow/blob/main/docs/deployment.md)의 저장소 배포 레퍼런스를 요약합니다.

## 1. 프로덕션 컨테이너 토폴로지

| 서비스 | 컨테이너 이미지 | 기본 포트 | 확장 모델 | 책임 |
| :--- | :--- | :--- | :--- | :--- |
| `backend` | `ghcr.io/unrealm-ai/kikonow/backend` | `8080` | **수평 확장 가능** | 유일한 공개 트래픽 진입점 (API, SSE, Web 정적 번들, `/docs`, `/blog`, `/healthz`, `/readyz`) |
| `event-hub` | `ghcr.io/unrealm-ai/kikonow/event-hub` | `8081` (프로브) / `8082` (내부) | **전역 액티브-스탠바이** | PostgreSQL Advisory Lock을 통한 리더 선출; 자동 스키마 마이그레이션 실행, 아웃바운드 IM 연결 유지, Cron 트리거 스케줄링 |
| `agent-engine` | `ghcr.io/unrealm-ai/kikonow/agent-engine` | `8083` (로컬 프로브) | **수평 확장 가능** | 고유하고 안정적인 `KIKO_ENGINE_HOST_ID` 필요; `KIKO_ENGINE_CAPACITY`(기본값 `100`)로 호스트당 동시 세션 수 제한 |
| `postgres` | `postgres:18.7` | `5432` | Primary-Replica HA / 관리형 PG | 도메인 팩트, 설정 버전, 암호화된 자격 증명 참조 및 신뢰할 수 있는 세션 이벤트 저장 |

PostgreSQL 16에서 업그레이드할 때는 쓰기를 중지하고 데이터베이스, 설정, 영구 저장소를 백업하세요. `/var/lib/postgresql`에 마운트한 새 PostgreSQL 18 볼륨에 덤프를 복원하고 롤백을 위해 기존 볼륨을 보관하세요. `./start.sh`는 이전 볼륨을 감지하면 실행 중인 서비스를 중지하기 전에 종료됩니다.

> [!CAUTION]
> **절대 `event-hub`, `agent-engine` 또는 `postgres` 포트를 공용 인터넷에 노출하지 마세요.** 단 하나의 공개 HTTPS 도메인만 `backend:8080`으로 라우팅하세요.

## 2. Nginx 리버스 프록시 및 필수 내부 경로 차단

`backend:8080`은 공개 경로와 내부 서비스 간 엔드포인트를 모두 제공하므로, **공개 리버스 프록시는 다음 접두사에 대해 반드시 HTTP `403`을 반환해야 합니다**:

- `/api/internal/v1/`
- `/mcp/task-delegation`
- `/mcp/platform-plugins/`
- `/mcp/task-space-history`
- `/mcp/task-progress`
- `/mcp/human-confirmations/`
- `/mcp/work-items/`

참고용 Nginx 서버 블록:

```nginx
server {
    listen 443 ssl http2;
    server_name kiko.example.com;

    # 1. 내부 협업 API 및 내부 MCP 엔드포인트에 대한 공개 접근 차단
    location ~ ^/(api/internal/v1|mcp/(task-delegation|task-space-history|task-progress|human-confirmations|work-items|platform-plugins))(/|$) {
        return 403;
    }

    # 2. /tasks/<token>은 베어러 토큰을 포함하므로 원시 URI나 오류 세부 정보를 절대 로깅하지 않음
    location ^~ /tasks/ {
        access_log off;
        error_log /dev/null crit;
        proxy_pass http://kiko_backend;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_cache off;
    }

    # 3. 실시간 SSE 이벤트 스트림에 대한 버퍼링 비활성화
    location ~ ^/api/v1/.*/events/stream$ {
        proxy_pass http://kiko_backend;
        proxy_http_version 1.1;
        proxy_set_header Connection "";
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_buffering off;
        proxy_cache off;
        proxy_read_timeout 3600s;
    }

    # 4. 기타 모든 공개 경로 (SPA 워크벤치, /docs/, /blog/, /llms.txt 등)
    location / {
        proxy_pass http://kiko_backend;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        client_max_body_size 100m;
    }
}
```

## 3. 핵심 환경 변수 레퍼런스

| 변수 | 서비스 | 필수 | 설명 |
| :--- | :--- | :---: | :--- |
| `DATABASE_URL` | `backend` / `agent-engine` | 예 | PostgreSQL 18+ 연결 DSN (`event-hub`는 `EVENT_HUB_DATABASE_URL` 사용) |
| `KIKO_AUTH_SECRET` | `backend` | 예 | 세션 서명 및 데이터베이스 자격 증명 암호화용 고엔트로피 랜덤 키(**32바이트 이상**); **초기화 후 절대 함부로 순환하지 마세요** |
| `KIKO_PUBLIC_ORIGIN` | `backend` | 예 | 외부 브라우저 오리진 (예: `https://kiko.example.com`, 끝에 `/` 없음) |
| `KIKO_ENGINE_TOKEN` | `backend` / `agent-engine` | 예 | 내부 공유 인증 토큰 (**32바이트 이상**, 두 서비스에서 일치해야 함) |
| `KIKO_HUB_TOKEN` | `backend` / `event-hub` | 예 | 내부 공유 인증 토큰 (**32바이트 이상**, 두 서비스에서 일치해야 함) |
| `KIKO_STORAGE_LOCAL_ROOT` | `backend` / `agent-engine` | 아니요 | 영구 스토리지 루트 디렉터리 (컨테이너 기본값: `/mnt/kikonow`) |
| `KIKO_STORAGE_S3_*` | `backend` / `agent-engine` | 아니요 | 변수를 하나라도 설정하면 S3 호환 스토리지가 활성화됨; 불완전한 설정은 시작 시 즉시 실패함 (로컬 디스크로의 조용한 폴백 없음) |
| `KIKO_TRUSTED_PROXY_CIDRS` | `backend` | 아니요 | 신뢰할 수 있는 리버스 프록시 서브넷 (쉼표로 구분된 CIDR) |
| `KIKO_MCP_PRIVATE_CIDRS` | `backend` | 아니요 | 레거시 가져오기 전용. 초기화 후에는 플랫폼 관리 > 연동에서 사설 MCP 액세스를 관리하세요. 재시작이 필요하지 않습니다. |
| `KIKO_ALLOW_HTTP_IP_ORIGIN` | `backend` | 아니요 | 신뢰할 수 있는 사설 네트워크에서 일반 HTTP + IP로 접근하는 경우에만 명시적으로 `true`로 설정 |

## 4. 백업해야 할 세 가지 필수 자산 (재해 복구 및 업그레이드)

1. **전체 PostgreSQL 덤프** (`pg_dump` 또는 일관된 볼륨 스냅샷);
2. **설정 파일 및 시크릿**: `.env` (특히 `KIKO_AUTH_SECRET`) 및 `.kiko-local/`;
3. **영구 스토리지 및 객체 저장소**: `KIKO_STORAGE_LOCAL_ROOT` (프로젝트 파일, 세션 이력, 업로드 영수증) 및 로컬 또는 S3의 불변 Skill 패키지와 산출물.
