import { D2ApiError } from '../../api/client';
import { formatDateTime, t, type MessageKey } from '../../i18n';

export function deviceTime(timestamp?: string) {
  return formatDateTime(timestamp, { dateStyle: 'medium', timeStyle: 'medium' }, '—');
}

const actions = new Map<string, MessageKey>([
  ['read', 'settings.devices.read'],
  ['create', 'settings.devices.create'],
  ['count-lines', 'settings.devices.countLines'],
  ['window', 'settings.devices.window'],
  ['device_read_text', 'settings.devices.read'],
  ['device_create_text', 'settings.devices.create'],
  ['device_run_action', 'settings.devices.countLines'],
  ['device_set_text', 'settings.devices.setText'],
  ['device_press', 'settings.devices.press'],
  ['device_window_snapshot', 'settings.devices.snapshot'],
  ['device_status', 'settings.devices.checkStatus'],
  ['device_operation_status', 'settings.devices.checkOperation'],
]);
export function actionName(action: string) {
  const key = actions.get(action);
  return key ? t(key) : action;
}

const errors = new Map<string, MessageKey>([
  ['invalid_pairing_code', 'settings.devices.invalidCode'],
  ['pairing_expired', 'settings.devices.expiredCode'],
  ['pairing_claimed', 'settings.devices.claimedCode'],
  ['agent_mismatch', 'settings.devices.agentMismatch'],
  ['agent_forbidden', 'settings.devices.agentForbidden'],
  ['device_conflict', 'settings.devices.deviceConflict'],
  ['rate_limited', 'settings.devices.rateLimited'],
  ['device_offline', 'settings.devices.lostConnection'],
  ['device_unavailable', 'settings.devices.lostConnection'],
  ['device_not_found', 'settings.devices.missingDevice'],
  ['permission_denied', 'settings.devices.denied'],
  ['invalid_arguments', 'settings.devices.invalidArguments'],
  ['unsafe_path', 'settings.devices.invalidPath'],
  ['file_not_found', 'settings.devices.notFound'],
  ['already_exists', 'settings.devices.exists'],
  ['invalid_text', 'settings.devices.invalidText'],
  ['file_too_large', 'settings.devices.tooLarge'],
  ['command_failed', 'settings.devices.commandFailed'],
  ['command_timeout', 'settings.devices.timedOut'],
  ['operation_timeout', 'settings.devices.timedOut'],
  ['operation_cancelled', 'settings.devices.cancelled'],
  ['operation_failed', 'settings.devices.failed'],
  ['stale_snapshot', 'settings.devices.windowChanged'],
  ['window_changed', 'settings.devices.windowChanged'],
  ['outcome_unknown', 'settings.devices.uncertainOutcome'],
  ['operation_unknown', 'settings.devices.uncertainOutcome'],
]);

export function operationError(code: string) {
  const key = errors.get(code);
  return key ? t(key) : code;
}

export function requestError(error: unknown, write = false) {
  if (error instanceof D2ApiError) {
    const key = errors.get(error.code);
    const suffix = error.requestId ? t('api.platform.requestIdSuffix', { id: error.requestId }) : '';
    if (key) return t(key) + suffix;
    if (error.status === 401 || error.status === 403) return t('settings.devices.noAccess') + suffix;
    if (error.status === 404) return t('settings.devices.unavailable') + suffix;
    if (!write && error.code === 'INVALID_JSON_RESPONSE') return t('api.platform.invalidResponseFormat') + suffix;
    if (!write || (error.status >= 400 && error.status < 500)) return t('common.error.requestFailed') + suffix;
    return t('settings.devices.unconfirmed') + suffix;
  }
  if (write) return t('settings.devices.unconfirmed');
  return t(error instanceof Error && error.name === 'TimeoutError' ? 'common.error.timeout' : 'common.error.network');
}
