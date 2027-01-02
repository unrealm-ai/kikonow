import { spawn } from 'node:child_process';
import { createInterface } from 'node:readline';
import { fileURLToPath } from 'node:url';
import { isObject } from '../../core/policy.js';
import { DeviceError, type Result } from '../../core/types.js';

export interface WindowOptions {
  demo: boolean;
  english: boolean;
  language?: string;
  signal: AbortSignal;
  onClose(): void;
}

type Request = { op: 'start' | 'snapshot' | 'press' | 'set_text'; deadline: number } & Record<string, unknown>;

export interface WindowDriver {
  request(command: Request, signal: AbortSignal): Promise<Result>;
  close(): void;
}

const labels = {
  en: {
    title: 'Kiko Device Test Form', placeholder: 'Waiting for the device to enter text',
    input: 'Input', echo: 'Echo', result: 'Result',
    choose: 'Choose one trusted window',
    scope: 'Allow reading controls, entering text and pressing buttons in this window. Bring it to the foreground after pairing.',
    cancel: 'Cancel', confirm: 'Select window',
  },
  zh: {
    title: 'Kiko 设备测试表单', placeholder: '等待设备填写测试文本',
    input: '输入', echo: '回显', result: '结果',
    choose: '选择一个可信窗口',
    scope: '允许读取此窗口的控件、填写文本并点击按钮。配对后请将该窗口切换到前台。',
    cancel: '取消', confirm: '选择窗口',
  },
  'zh-tw': {
    title: 'Kiko 裝置測試表單', placeholder: '等待裝置填寫測試文字',
    input: '輸入', echo: '回顯', result: '結果',
    choose: '選擇一個可信任的視窗',
    scope: '允許讀取此視窗的控制項、填寫文字並點擊按鈕。配對後請將此視窗切到前景。',
    cancel: '取消', confirm: '選擇視窗',
  },
  ja: {
    title: 'Kiko デバイステストフォーム', placeholder: 'デバイスからの入力を待っています',
    input: '入力', echo: '表示', result: '結果',
    choose: '信頼できるウィンドウを 1 つ選択',
    scope: 'このウィンドウのコントロールの読み取り、テキスト入力、ボタンのクリックを許可します。ペアリング後、選択したウィンドウを前面に移動してください。',
    cancel: 'キャンセル', confirm: '選択',
  },
  ko: {
    title: 'Kiko 기기 테스트 양식', placeholder: '기기의 텍스트 입력을 기다리는 중',
    input: '입력', echo: '입력값 표시', result: '결과',
    choose: '신뢰할 수 있는 창 하나를 선택하세요',
    scope: '이 창에서 컨트롤 읽기, 텍스트 입력, 버튼 클릭을 허용합니다. 페어링 후 선택한 창을 앞으로 가져오세요.',
    cancel: '취소', confirm: '창 선택',
  },
  ar: {
    title: 'نموذج اختبار جهاز Kiko', placeholder: 'في انتظار إدخال النص من الجهاز',
    input: 'الإدخال', echo: 'عرض النص', result: 'النتيجة',
    choose: 'اختر نافذة واحدة موثوقة',
    scope: 'اسمح بقراءة عناصر التحكم وإدخال النص والنقر على الأزرار في هذه النافذة. بعد الإقران، ضع النافذة المحددة في المقدمة.',
    cancel: 'إلغاء', confirm: 'اختيار النافذة',
  },
  vi: {
    title: 'Biểu mẫu kiểm thử thiết bị Kiko', placeholder: 'Đang chờ thiết bị nhập văn bản',
    input: 'Nội dung nhập', echo: 'Hiển thị', result: 'Kết quả',
    choose: 'Chọn một cửa sổ đáng tin cậy',
    scope: 'Cho phép đọc các thành phần điều khiển, nhập văn bản và nhấn nút trong cửa sổ này. Sau khi ghép nối, hãy đưa cửa sổ đã chọn lên trước.',
    cancel: 'Hủy', confirm: 'Chọn cửa sổ',
  },
};

const nativeErrors = new Set([
  'permission_denied', 'window_changed', 'stale_snapshot', 'device_unavailable',
  'expired', 'cancelled', 'invalid_arguments', 'outcome_unknown',
]);

// A single private pipe stays bound to the same process for the entire share.
// A transport failure ends it. In particular, never replay a press or text edit.
export async function startDriver(options: WindowOptions): Promise<WindowDriver> {
  if (options.signal.aborted) throw new DeviceError('cancelled');
  if (process.platform !== 'darwin') throw new DeviceError('permission_denied');
  const executable = fileURLToPath(new URL('../../native/kiko-device-window', import.meta.url));
  const child = spawn(executable, [options.demo ? 'demo' : 'picker'], {
    stdio: ['pipe', 'pipe', 'ignore'], env: { PATH: '/usr/bin:/bin' },
  });
  const lines = createInterface({ input: child.stdout, crlfDelay: Infinity });
  let waiting: { receive(line: string): void; fail(reason: string): void } | undefined;
  let closed = false;
  let ready = false;
  const stop = (code: string, notify: boolean) => {
    if (closed) return;
    closed = true;
    options.signal.removeEventListener('abort', cancel);
    waiting?.fail(code);
    lines.close();
    child.kill();
    if (notify && ready) options.onClose();
  };
  const cancel = () => stop('cancelled', false);
  const disconnected = () => stop('device_unavailable', true);
  options.signal.addEventListener('abort', cancel, { once: true });
  child.once('error', disconnected);
  child.once('exit', disconnected);
  child.stdin.on('error', disconnected);
  lines.once('error', disconnected);
  lines.once('close', disconnected);
  lines.on('line', line => {
    if (waiting) waiting.receive(line);
    else disconnected();
  });

  const driver: WindowDriver = {
    close: cancel,
    async request(command, signal) {
      if (signal.aborted) throw new DeviceError('cancelled');
      if (closed || waiting) throw new DeviceError('device_unavailable');
      const remaining = command.deadline - Date.now();
      if (!(remaining > 0)) throw new DeviceError('expired');
      const write = command.op === 'set_text' || command.op === 'press';
      return new Promise<Result>((resolve, reject) => {
        const abort = () => stop('cancelled', true);
        const timer = setTimeout(() => stop('expired', true), Math.min(remaining, 90_000));
        signal.addEventListener('abort', abort, { once: true });
        function finish() {
          clearTimeout(timer);
          signal.removeEventListener('abort', abort);
          waiting = undefined;
        }
        waiting = {
          fail(code) {
            finish();
            reject(new DeviceError(write ? 'outcome_unknown' : code));
          },
          receive(line) {
            let value: unknown;
            try { value = JSON.parse(line); } catch { return disconnected(); }
            if (!isObject(value)) return disconnected();
            if ('error' in value) {
              if (typeof value.error !== 'string' || !nativeErrors.has(value.error)) return disconnected();
              finish();
              reject(new DeviceError(value.error));
            } else {
              finish();
              resolve(value);
            }
          },
        };
        child.stdin.write(JSON.stringify(command) + '\n');
      });
    },
  };
  try {
    const locale = options.language?.toLowerCase() ?? (options.english ? 'en' : 'zh');
    const key = locale === 'zh-tw' ? locale : locale.split('-')[0];
    if (!Object.hasOwn(labels, key)) throw new DeviceError('invalid_policy');
    const response = await driver.request({
      op: 'start', labels: labels[key as keyof typeof labels],
      deadline: Date.now() + (options.demo ? 10_000 : 90_000),
    }, options.signal);
    if (closed || response.ok !== true) throw new DeviceError('device_unavailable');
    ready = true;
    return driver;
  } catch (err) {
    driver.close();
    throw err;
  }
}
