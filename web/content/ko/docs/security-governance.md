---
title: "보안, 권한 및 엔터프라이즈 거버넌스"
seoTitle: "보안 및 거버넌스: RBAC, 범위 지정 역량, 암호화 및 SSRF"
description: "KIKO(KIKONOW, kikoteam.com) 보안 아키텍처에 대한 종합 개요: 워크스페이스 RBAC, 시나리오 범위 지정 권한 부여, 암호화된 시크릿 저장소, 채널 신원 확인, 공유 링크 유출 방지 및 MCP 사설 네트워크 허용 목록."
directAnswer: "KIKO(KIKONOW, kikoteam.com)는 Backend 서버 내부에 모든 권한 부여 결정을 집중시킵니다: 3단계 워크스페이스 RBAC(owner/admin/member), DM/그룹/트리거 전반에 범위가 지정된 버전 고정 CapabilityPackage, 암호화된 비노출 자격 증명, HttpOnly Cookie + CSRF 보호, 초대/작업 링크의 no-referrer 보호 및 사설 네트워크 MCP 엔드포인트를 위한 명시적 CIDR 허용 목록."
category: governance
order: 2
updatedAt: "2026-12-06"
publishedAt: "2026-12-06"
translationKey: security-governance
tags: ["보안", "권한", "RBAC", "거버넌스", "프라이버시"]
keywords: ["AI 직원 보안", "엔터프라이즈 AI 접근 제어", "디지털 워커 컴플라이언스", "KIKO 보안 아키텍처", "MCP 보안"]
related:
  - /ko/docs/human-in-the-loop/
  - /ko/docs/im-channels/
  - /ko/docs/self-hosted-deployment/
faq:
  - q: "일반 워크스페이스 멤버가 모델 API 키나 플러그인 시크릿을 보거나 내보낼 수 있나요?"
    a: "아니요. 멤버는 설정 페이지에서 읽기 전용 접근으로 제한될 뿐만 아니라, 소유자와 관리자조차도 한 번 저장된 이후에는 API나 UI를 통해 평문 시크릿(모델, SMTP, OAuth 또는 MCP용)을 볼 수 없습니다. 모든 시크릿은 KIKO_AUTH_SECRET으로 암호화되어 데이터베이스에 저장됩니다."
  - q: "KIKO가 기본적으로 전역에 Referrer-Policy: no-referrer를 적용하는 이유는 무엇인가요?"
    a: "익명 작업 상세 링크(/tasks/<token>)와 워크스페이스 초대 링크(/invite/<token>)는 민감한 베어러 토큰을 포함할 수 있습니다. Referrer-Policy: no-referrer, Cache-Control: no-store 및 X-Robots-Tag: noindex, nofollow, noarchive를 유지하면 아웃바운드 Referer 헤더나 검색 엔진 색인을 통해 토큰이 유출되는 것을 방지할 수 있습니다."
  - q: "기업은 내부 MCP 설정이 SSRF 포트 스캐닝에 악용되는 것을 어떻게 방지할 수 있나요?"
    a: "셀프 호스팅 배포는 기본적으로 사설 네트워크 주소를 차단합니다. 운영자는 MCP 사설 네트워크 설정에서 신뢰할 수 있는 특정 사설 서브넷을 허용할 수 있으며, 루프백 및 링크-로컬 주소는 영구적으로 차단되어 절대 허용되지 않습니다."
---

프로덕션 엔터프라이즈 팀을 위해 설계된 **KIKO(KIKONOW, `kikoteam.com`)**는 **기본 거부(default deny), 최소 권한(least privilege), 서버 측 강제(server-side enforcement), 정직한 상태 보고(honest status reporting)**라는 네 가지 보안 엔지니어링 원칙을 준수합니다. 프론트엔드는 서버 응답에서 허용된 작업만 렌더링하며, `backend`는 실행 전에 모든 인증, 권한 부여 및 경계 검사를 수행합니다.

## 1. 인증 및 역할 기반 접근 제어 (RBAC)

| 범위 | 역할 | 핵심 권한 |
| :--- | :--- | :--- |
| **인스턴스** | `is_platform_admin` (플랫폼 관리자) | 공식 템플릿, 공식 호스팅 모델 및 크레딧, SMTP 메일 및 가입 정책, GitHub 플러그인 OAuth, 공개 랜딩 페이지 및 사용자 플랫폼 역할 관리 |
| **워크스페이스** | `owner` / `admin` | 워크스페이스 설정, 멤버 초대 및 활성화, 공유 모델 풀, Skill/MCP 라이브러리, AI 직원 설정, CapabilityPackage 권한 부여, IM 채널 바인딩 및 트리거 관리 |
| **워크스페이스** | `member` | 권한이 부여된 AI 직원과 채팅, 작업 위임, 본인 또는 권한이 있는 작업 기록 및 산출물 조회, 할당된 휴먼 인 더 루프 승인 응답; 설정 뷰는 읽기 전용 |

- **세션 모델**: 실제 배포에서는 **HttpOnly Cookie**(HTTPS 환경에서 자동으로 `Secure` 활성화)를 사용하며 세션 베어러 토큰을 `localStorage`에 절대 저장하지 않습니다. 모든 쓰기 작업은 **CSRF 보호 헤더**를 검증합니다.
- **낙관적 동시성 제어 (CAS)**: 워크스페이스 설정, 멤버 역할, 모델 프로필, 직원 설정, 사용 범위 및 랜딩 페이지는 리소스 `version`을 포함하여 동시 편집 시 서로의 변경 사항을 조용히 덮어쓰는 것을 방지합니다.

## 2. 4계층 독립 권한 부여 매트릭스

KIKO에서 채널을 넘나드는 모든 도구 호출은 **4개의 독립적인 게이트**를 통과해야 합니다:

1. **직원 사용 범위**: 멤버, 부서 또는 그룹이 직원의 **통합 사용 설정** 허용 목록과 일치해야 하며 어떤 거부 목록 규칙에도 해당하지 않아야 합니다(**거부 우선**);
2. **CapabilityPackage 시나리오 범위**: CapabilityPackage가 호출이 발생한 컨텍스트(`DM`, `그룹 채팅` 또는 `트리거`)를 허용해야 합니다;
3. **도구 작업 하위 집합**: 요청된 MCP 도구가 해당 CapabilityPackage 내부에서 명시적으로 선택된 작업 목록에 속해야 합니다;
4. **그룹 이력 공유 정책**: 다른 그룹의 컨텍스트를 읽는 경우, 요청이 명시적으로 설정된 상호 연결된 프로젝트 그룹 또는 단방향 동기화 정책과 일치해야 합니다.

> [!NOTE]
> **외부 신원 에포크 바인딩**: 모든 IM 외부 주체는 `binding_id`와 `identity_epoch`를 모두 기록합니다. 봇 자격 증명이 순환되거나 다시 바인딩되면 이전 에포크의 참조는 자동으로 만료됩니다. 해결되지 않은 레거시 ID는 관리자가 명시적으로 정리할 수 있도록 UI에 계속 표시되며 표시 이름으로 조용히 재매핑되지 않습니다.

## 3. 자격 증명 및 시크릿 보호

- **저장 시 암호화, 절대 재노출 안 함**: LLM API 키, MCP 플러그인 시크릿, IM 봇 시크릿, SMTP 비밀번호 및 OAuth 클라이언트 시크릿은 고엔트로피 `KIKO_AUTH_SECRET`(32바이트 이상)을 사용해 암호화됩니다. 편집 시 시크릿 필드를 비워 두면 기존 암호문이 유지되며, 대상 URL이나 프로토콜을 변경하면 기존 시크릿이 의도치 않게 새 호스트로 전송되지 않도록 재테스트와 자격 증명 교체를 강제합니다.
- **일회성 Webhook 시크릿**: 외부 이벤트 트리거를 생성할 때 생성된 시크릿은 브라우저 메모리에 한 번만 표시되며 대화 상자를 닫으면 즉시 지워집니다.
- **변조 방지 모델 프로브 영수증**: 모델 프로필을 저장하기 전에 `backend`가 실시간 연결 프로브를 실행하고 단기 영수증을 발급합니다. 엔드포인트나 자격 증명을 편집하면 영수증이 무효화되며 서버가 저장 시 이를 다시 검증합니다.

## 4. 링크 및 네트워크 경계 보호

| 보호 대상 | 플랫폼 내장 제어 | 배포 측 권장 사항 |
| :--- | :--- | :--- |
| `/tasks/<token>` 작업 공유 링크 | `Cache-Control: no-store`, `Referrer-Policy: no-referrer`, `X-Robots-Tag: noindex, nofollow, noarchive` | Nginx/CDN/WAF에서 이 경로에 대한 원시 URI 로깅 비활성화 ([셀프 호스팅 배포 가이드](/ko/docs/self-hosted-deployment/) 참조) |
| `/invite/<token>` 워크스페이스 초대 | 읽는 즉시 주소 표시줄에서 제거, 페이지 메모리에만 유지, Storage나 로그에 절대 기록하지 않음, 위 보안 헤더 포함 | 리버스 프록시 액세스 로그에 전체 초대 URL 기록 방지 |
| 내부 협업 및 내부 MCP 경로 | 내부 `KIKO_ENGINE_TOKEN` / `KIKO_HUB_TOKEN` 요청만 수락 | 공개 리버스 프록시에서 `/api/internal/v1/` 및 6개의 모든 내부 `/mcp/*` 접두사에 대해 HTTP `403` 반환 |
| 원격 MCP 아웃바운드 요청 | 기본적으로 사설 네트워크 차단; 루프백 및 링크-로컬 주소 영구 거부 | 사내 내부 MCP 서버에 연결하려면 플랫폼 관리 > 연동에서 정확한 CIDR을 나열 |
| Markdown 렌더링 | 채팅 및 정적 문서 모두에서 원시 HTML 비활성화, `javascript:` 및 `data:` URI 차단, 외부 링크를 새 탭으로 격리 | — |
