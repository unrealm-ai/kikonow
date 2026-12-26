<script setup lang="ts">
import Direction2App from './direction2/Direction2App.vue';
import PublicTaskDetailView from './direction2/views/PublicTaskDetailView.vue';
import PublicLegalDocumentView from './direction2/views/PublicLegalDocumentView.vue';
import { publicTaskToken } from './direction2/api/public-task';
import { parseLegalRoute } from './direction2/api/legal';
import './direction2/styles/design-tokens.css';
import './direction2/styles/grokbot-chat.css';

const publicRoute = /^\/tasks(?:\/|$)/.test(location.pathname);
const token = publicRoute ? publicTaskToken(location.pathname) || '' : '';
const legalRoute = publicRoute ? { isLegalRoute: false, slug: '' } : parseLegalRoute(location.pathname);
</script>

<template>
  <PublicTaskDetailView v-if="publicRoute" :token="token" />
  <PublicLegalDocumentView v-else-if="legalRoute.isLegalRoute" :initial-slug="legalRoute.slug" />
  <Direction2App v-else />
</template>
