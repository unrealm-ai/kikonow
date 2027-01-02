import { createInterface, type Interface } from 'node:readline';
import { Writable } from 'node:stream';
import { DeviceError, type Grant, type SessionEvent } from '../core/types.js';

const languages = ['zh', 'en', 'zh-tw', 'ja', 'ko', 'ar', 'vi'];
const messages = {
  email: ['登录邮箱', 'Email', '登入信箱', 'メールアドレス', '이메일', 'البريد الإلكتروني', 'Email'],
  password: ['密码', 'Password', '密碼', 'パスワード', '비밀번호', 'كلمة المرور', 'Mật khẩu'],
  otp: ['邮箱验证码', 'Email verification code', '信箱驗證碼', 'メール認証コード', '이메일 인증 코드', 'رمز التحقق بالبريد', 'Mã xác minh email'],
  code: ['设备配对码', 'Device code', '裝置配對碼', 'ペアリングコード', '기기 페어링 코드', 'رمز إقران الجهاز', 'Mã ghép nối'],
  scope: ['工作区内本人可用的所有员工', 'All employees available to me in this workspace', '工作區內我能使用的所有員工', 'このワークスペースで利用できる全従業員', '이 작업 공간에서 사용 가능한 모든 직원', 'جميع الموظفين المتاحين لي في مساحة العمل', 'Mọi nhân viên tôi có thể sử dụng trong không gian này'],
  confirm: ['内容可能进入模型与会话记录。仅向可信账号开放，输入 yes 确认', 'Content may enter the model and chat history. Type yes only for a trusted account', '內容可能傳給模型並留在對話紀錄中。僅對信任的帳號輸入 yes', '内容はモデルに送られ履歴に残る場合があります。信頼できる相手なら yes と入力', '내용이 모델로 전송되고 대화에 기록될 수 있습니다. 신뢰하는 계정이면 yes 입력', 'قد يُرسل المحتوى إلى النموذج ويُحفظ في المحادثة. اكتب yes فقط لحساب موثوق', 'Nội dung có thể gửi tới mô hình và lưu trong hội thoại. Chỉ nhập yes nếu tin cậy tài khoản'],
  stop: ['按 Ctrl+C 停止共享', 'Press Ctrl+C to stop sharing', '按 Ctrl+C 停止共享', 'Ctrl+C で共有を停止', 'Ctrl+C로 공유 중지', 'اضغط Ctrl+C لإيقاف المشاركة', 'Nhấn Ctrl+C để dừng chia sẻ'],
  focus: ['请将所选窗口切到前台', 'Bring the selected window to the foreground', '請將所選視窗切到前景', '選択したウインドウを前面に移動してください', '선택한 창을 앞으로 가져오세요', 'ضع النافذة المحددة في المقدمة', 'Đưa cửa sổ đã chọn lên trước'],
  help: ['默认只读。未指定员工时允许本人可用的员工。', 'Read-only by default. Omit --agent to allow all employees available to you.', '預設唯讀。未指定員工時允許本人可用的員工。', '既定は読み取り専用です。--agent を省略すると利用可能な全従業員を許可します。', '기본값은 읽기 전용입니다. --agent 생략 시 사용 가능한 모든 직원을 허용합니다.', 'القراءة فقط افتراضيًا. حذف --agent يسمح بكل الموظفين المتاحين لك.', 'Mặc định chỉ đọc. Bỏ --agent để cho phép mọi nhân viên bạn có thể sử dụng.'],
};

export function safe(text: string): string {
  return text.replace(/[\p{Cc}\p{Cf}\p{Zl}\p{Zp}]/gu, '?');
}

export class Terminal {
  private lines?: Interface;
  private iterator?: AsyncIterator<string>;
  private muted = false;
  private readonly language: number;
  constructor(language = 'zh') {
    const raw = language.toLowerCase();
    this.language = languages.indexOf(raw === 'zh-tw' ? raw : raw.split('-')[0]);
    if (this.language < 0) throw new DeviceError('invalid_policy');
  }
  get english(): boolean { return this.language !== 0 && this.language !== 2; }
  text(key: keyof typeof messages) { return messages[key][this.language]; }
  info(text: string) { process.stderr.write(safe(text) + '\n'); }
  field(key: string, value: string) { process.stdout.write(key + '=' + safe(value) + '\n'); }

  help() {
    this.info('kiko-device serve --server URL --root DIR [--allow read,create,count-lines] [--agent UUID] [--name LABEL] [--state-dir DIR]');
    this.info('kiko-device authorize --server URL --workspace UUID [--agent UUID]');
    this.info('kiko-device revoke --server URL --workspace UUID --grant UUID');
    this.info('kiko-device host --stdio');
    if (process.platform === 'darwin') {
      this.info('kiko-device serve --server URL --window-picker [--agent UUID]');
      this.info('kiko-device demo-window --server URL [--agent UUID]');
    }
    this.info('--lang ' + languages.join(', '));
    this.info(this.text('help'));
  }

  async prompt(key: 'email' | 'password' | 'otp' | 'code' | 'confirm', signal: AbortSignal) {
    if (signal.aborted) throw new DeviceError('cancelled');
    const secret = key === 'password' || key === 'otp' || key === 'code';
    if (!this.iterator) {
      const output = new Writable({
        write: (chunk, _encoding, done) => {
          if (!this.muted) process.stderr.write(chunk);
          done();
        },
      });
      const rl = createInterface({ input: process.stdin, output, terminal: !!process.stdin.isTTY, historySize: 0 });
      this.lines = rl;
      rl.on('SIGINT', () => rl.close());
      this.iterator = rl[Symbol.asyncIterator]();
    }
    process.stderr.write(this.text(key) + ' ');
    const abort = () => this.close();
    signal.addEventListener('abort', abort, { once: true });
    this.muted = secret;
    try {
      const line = await this.iterator.next();
      if (line.done || !line.value || signal.aborted) throw new DeviceError('denied');
      return line.value;
    } finally {
      signal.removeEventListener('abort', abort);
      this.muted = false;
      if (secret && process.stdin.isTTY) process.stderr.write('\n');
    }
  }

  scope(agentId?: string, name?: string) {
    this.info(agentId ? (name ?? '') + ' ' + agentId : this.text('scope'));
  }

  async confirm(grant: Grant, signal: AbortSignal) {
    this.info(grant.owner_name + ' / ' + grant.workspace_name + ' (' + grant.workspace_id + ')');
    this.scope(grant.agent_id, grant.agent_name);
    this.info('[' + grant.capabilities.join(', ') + '] ' + grant.expires_at);
    try {
      return (await this.prompt('confirm', signal)) === 'yes';
    } finally {
      this.close();
    }
  }

  event(message: SessionEvent) {
    switch (message.event) {
      case 'pairing': this.field('user_code', message.user_code); break;
      case 'online':
        this.field('grant_id', message.grant.grant_id);
        this.field('status', 'online');
        this.info(this.text('stop'));
        break;
      case 'reconnecting': this.field('reconnecting', String(message.attempt)); break;
      case 'executing': this.field('operation', message.operation_id + ' ' + message.tool); break;
      case 'operation_finished':
        this.field('receipt', [message.operation_id, message.status, message.error_code].filter(Boolean).join(' '));
        break;
    }
  }

  close() {
    this.lines?.close();
    process.stdin.pause();
  }
}
