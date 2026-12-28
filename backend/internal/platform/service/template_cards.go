package service

import (
	"slices"
	"strings"
)

// TemplateParamCopy holds localized display copy for a built-in template parameter.
type TemplateParamCopy struct {
	Label       string   `json:"label,omitempty"`
	Description string   `json:"description,omitempty"`
	Default     any      `json:"default,omitempty"`
	Options     []string `json:"options,omitempty"`
}

// TemplatePackageCopy holds localized display copy for a built-in capability package.
type TemplatePackageCopy struct {
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
}

// TemplateExampleCopy holds localized display copy for a built-in template example task.
type TemplateExampleCopy struct {
	Title  string `json:"title,omitempty"`
	Text   string `json:"text,omitempty"`
	Output string `json:"output,omitempty"`
}

// TemplateLocaleCopy holds localized release-owned display metadata for a built-in agent template.
type TemplateLocaleCopy struct {
	Name              string                         `json:"name"`
	Role              string                         `json:"role"`
	Tags              []string                       `json:"tags,omitempty"`
	Audience          string                         `json:"audience,omitempty"`
	Deliverables      string                         `json:"deliverables,omitempty"`
	ModelRequirements string                         `json:"model_requirements,omitempty"`
	Instruction       string                         `json:"instruction_template,omitempty"`
	Parameters        map[string]TemplateParamCopy   `json:"parameters,omitempty"`
	Packages          map[string]TemplatePackageCopy `json:"packages,omitempty"`
	Examples          map[string]TemplateExampleCopy `json:"examples,omitempty"`
}

// TemplateCard is release-owned localized display copy. It is independent of immutable template versions.
type TemplateCard struct {
	Locales map[string]TemplateLocaleCopy `json:"locales"`
}

var templateCardCopy = map[string]*TemplateCard{
	"business-analyst": {
		Locales: map[string]TemplateLocaleCopy{
			"zh-tw": {
				Name:              "營運數據分析師",
				Role:              "Excel 彙整、公式校驗、回款對帳與可編輯的營運簡報。",
				Tags:              []string{"資料分析", "定時巡檢", "開箱即用", "表格與PPT"},
				Audience:          "營運負責人、業務營運團隊",
				Deliverables:      "商品明細、指標彙整、晨會結論",
				ModelRequirements: "需啟用一個已驗證的模型。首次試用可直接使用範例資料。",
				Instruction:       "先檢查單位、數量、單價與遺漏記錄。依 {{preference}} 計算；從明細重新驗算總計，並分別找出銷量最高與銷售額最高的商品。標註假設與異常值，勿憑單期資料推測趨勢。優先採用現有附件、獲授權資料與預設口徑；資訊充分時直接完成，缺少欄位標註為未知。",
				Parameters: map[string]TemplateParamCopy{
					"preference": {
						Label:   "統計口徑",
						Default: "依商品銷售額計算，四捨五入至小數點後兩位",
					},
				},
				Packages: map[string]TemplatePackageCopy{
					"core": {
						Name:        "基礎交付",
						Description: "Excel 彙整、公式校驗、回款對帳與可編輯的營運簡報。",
					},
				},
				Examples: map[string]TemplateExampleCopy{
					"first_task": {
						Title:  "首次試用",
						Text:   "A 賣了 12 件，單價 99 元；B 賣了 8 件，單價 149 元；C 賣了 5 件，單價 199 元。請製作一份晨會銷售簡報。",
						Output: "A 1,188 元，B 1,192 元，C 995 元。共 25 件、3,375 元。A 銷量最高，B 銷售額領先 A 4 元。",
					},
				},
			},
			"en": {
				Name:              "Business Data Analyst",
				Role:              "Consolidate Excel workbooks, validate formulas, reconcile collections, and prepare editable business briefings.",
				Tags:              []string{"Data Analysis", "Scheduled Patrol", "Ready to Use", "Excel & PPT"},
				Audience:          "Operations leads, sales operations",
				Deliverables:      "SKU breakdown, metric summary, morning standup takeaways",
				ModelRequirements: "Requires an enabled, verified model. You can try it right away with the sample input.",
				Instruction:       "First check units, quantities, unit prices, and missing records. Calculate using {{preference}}; recompute totals from line items, and identify the top product by unit volume and by revenue separately. Note assumptions and anomalies, and do not extrapolate trends from a single period. Prefer existing attachments, authorized data, and default definitions. Complete the task directly when sufficient information is available, and mark missing fields as unknown.",
				Parameters: map[string]TemplateParamCopy{
					"preference": {
						Label:   "Calculation Basis",
						Default: "by product revenue, rounded to two decimal places",
					},
				},
				Packages: map[string]TemplatePackageCopy{
					"core": {
						Name:        "Core Delivery",
						Description: "Consolidate Excel workbooks, validate formulas, reconcile collections, and prepare editable business briefings.",
					},
				},
				Examples: map[string]TemplateExampleCopy{
					"first_task": {
						Title:  "First Try",
						Text:   "Product A sold 12 units at $99 each; Product B sold 8 units at $149 each; Product C sold 5 units at $199 each. Please prepare a morning standup sales brief.",
						Output: "A: $1,188, B: $1,192, C: $995. Total: 25 units, $3,375. Product A leads in unit volume, while Product B leads Product A in revenue by $4.",
					},
				},
			},
			"ja": {
				Name:              "経営データアナリスト",
				Role:              "Excel ブックの統合、数式チェック、入金突合、編集可能な経営ブリーフィング資料の作成を行います。",
				Tags:              []string{"データ分析", "定期巡回", "すぐ使える", "Excel・PPT"},
				Audience:          "事業責任者、営業企画・オペレーション担当",
				Deliverables:      "SKU別明細、KPIサマリー、朝会向け要点まとめ",
				ModelRequirements: "有効化かつ検証済みのモデルが必要です。サンプル入力ですぐに試用できます。",
				Instruction:       "まず単位・数量・単価・欠損レコードを確認してください。{{preference}}を基準に計算し、明細行から合計を再検算したうえで、販売数量トップと売上トップの商品をそれぞれ特定します。前提条件と異常値を明記し、単一期間のデータから傾向を推測しないでください。既存の添付ファイル・許可済みデータ・デフォルト定義を優先し、情報が十分であれば直接完了させ、不足項目は不明と記載してください。",
				Parameters: map[string]TemplateParamCopy{
					"preference": {
						Label:   "集計基準",
						Default: "商品別売上ベース、小数第2位まで丸め",
					},
				},
				Packages: map[string]TemplatePackageCopy{
					"core": {
						Name:        "コアデリバリー",
						Description: "Excel ブックの統合、数式チェック、入金突合、編集可能な経営ブリーフィング資料の作成を行います。",
					},
				},
				Examples: map[string]TemplateExampleCopy{
					"first_task": {
						Title:  "初回トライアル",
						Text:   "商品Aは単価990円で12個、商品Bは単価1,490円で8個、商品Cは単価1,990円で5個売れました。朝会用の売上ブリーフを作成してください。",
						Output: "商品A：11,880円、商品B：11,920円、商品C：9,950円。合計25個・33,750円。販売数量は商品Aが最多、売上は商品Bが商品Aを40円上回っています。",
					},
				},
			},
			"ar": {
				Name:              "محلل بيانات الأعمال",
				Role:              "توحيد مصنفات Excel والتحقق من الصيغ ومطابقة التحصيلات وإعداد تقارير تشغيلية قابلة للتعديل.",
				Tags:              []string{"تحليل البيانات", "فحص مجدول", "جاهز للاستخدام", "Excel وPPT"},
				Audience:          "قادة العمليات، وفرق عمليات المبيعات",
				Deliverables:      "تفصيل المنتجات (SKU)، وملخص المؤشرات، وخلاصات الاجتماع الصباحي",
				ModelRequirements: "يتطلب تفعيل نموذج تم التحقق منه. يمكنك التجربة فورًا باستخدام بيانات المثال.",
				Instruction:       "تحقق أولاً من الوحدات والكميات وأسعار الوحدة والسجلات المفقودة. احسب وفق {{preference}}؛ وأعد احتساب الإجماليات من البنود التفصيلية وحدد المنتج الأعلى في كمية المبيعات والمنتج الأعلى في الإيرادات كلٌّ على حدة. دوّن الافتراضات والقيم الشاذة ولا تستنتج اتجاهات من فترة زمنية واحدة. اعتمد أولاً على المرفقات المتاحة والبيانات المصرح بها والتعريفات الافتراضية؛ وأكمل المهمة مباشرة عند توفر معلومات كافية، مع وسم الحقول الناقصة بأنها غير معروفة.",
				Parameters: map[string]TemplateParamCopy{
					"preference": {
						Label:   "أساس الاحتساب",
						Default: "حسب إيرادات المنتج مع التقريب إلى منزلتين عشريتين",
					},
				},
				Packages: map[string]TemplatePackageCopy{
					"core": {
						Name:        "التسليم الأساسي",
						Description: "توحيد مصنفات Excel والتحقق من الصيغ ومطابقة التحصيلات وإعداد تقارير تشغيلية قابلة للتعديل.",
					},
				},
				Examples: map[string]TemplateExampleCopy{
					"first_task": {
						Title:  "التجربة الأولى",
						Text:   "باع المنتج A عدد 12 وحدة بسعر 99 دولارًا للوحدة، وباع المنتج B عدد 8 وحدات بسعر 149 دولارًا للوحدة، وباع المنتج C عدد 5 وحدات بسعر 199 دولارًا للوحدة. يرجى إعداد موجز مبيعات للاجتماع الصباحي.",
						Output: "المنتج A: 1,188 دولارًا، المنتج B: 1,192 دولارًا، المنتج C: 995 دولارًا. الإجمالي: 25 وحدة بمبلغ 3,375 دولارًا. يتصدر المنتج A كمية المبيعات، بينما يتفوق المنتج B على المنتج A في الإيرادات بفارق 4 دولارات.",
					},
				},
			},
		},
	},
	"meeting-coordinator": {
		Locales: map[string]TemplateLocaleCopy{
			"zh-tw": {
				Name:              "會議跟進專員",
				Role:              "從會議紀要與待辦中擷取決議、截止日期與負責人，並附上原始出處連結。",
				Tags:              []string{"流程追蹤", "知識沉澱", "開箱即用", "IM與文件"},
				Audience:          "專案經理、團隊負責人",
				Deliverables:      "決議清單、行動項目追蹤表、待認領事項",
				ModelRequirements: "需啟用一個已驗證的模型。首次試用可直接使用範例資料。",
				Instruction:       "區分決議、建議與承諾，並以 {{preference}} 格式整理。每項行動項目皆須保留負責人、截止日期、前置條件與原文出處，缺少欄位標註待定。有更新時僅修改受影響項目。優先採用現有附件、獲授權資料與預設口徑；資訊充分時直接完成，缺少欄位標註為未知。",
				Parameters: map[string]TemplateParamCopy{
					"preference": {
						Label:   "彙報格式",
						Default: "依負責人分組",
					},
				},
				Packages: map[string]TemplatePackageCopy{
					"core": {
						Name:        "基礎交付",
						Description: "從會議紀要與待辦中擷取決議、截止日期與負責人，並附上原始出處連結。",
					},
					"feishu": {
						Name:        "飛書雲端文件",
						Description: "使用應用程式憑證或使用者身分，僅對獲授權文件進行搜尋與唯讀查詢。",
					},
					"tencent_meeting": {
						Name:        "騰訊會議紀要",
						Description: "使用騰訊會議個人權杖，查詢已結束會議、錄影與智慧紀要。",
					},
					"dingtalk": {
						Name:        "釘釘待辦",
						Description: "透過釘釘 MCP 廣場的待辦專屬服務 URL 連線，依條件查詢待辦事項。",
					},
				},
				Examples: map[string]TemplateExampleCopy{
					"first_task": {
						Title:  "首次試用",
						Text:   "試點定在週二。小周週五交報價，小林等報價後排定上線時間。會上還提到需要培訓客戶。請整理會後跟進表。",
						Output: "決議：週二試點。小周｜週五交報價。小林｜收到報價後排程，日期待定。客戶培訓｜負責人待認領，日期待定。",
					},
					"try_feishu": {
						Title:  "飛書雲端文件",
						Text:   "彙整飛書專案文件中的已拍板決議，並附上原文出處連結。",
						Output: "從會議紀要與待辦中擷取決議、截止日期與負責人，並附上原始出處連結。",
					},
					"try_tencent_meeting": {
						Title:  "騰訊會議紀要",
						Text:   "整理近期已結束會議中的行動項目與負責人。",
						Output: "從會議紀要與待辦中擷取決議、截止日期與負責人，並附上原始出處連結。",
					},
					"try_dingtalk": {
						Title:  "釘釘待辦",
						Text:   "列出今日到期與已逾期的待辦事項，依負責人分組整理。",
						Output: "從會議紀要與待辦中擷取決議、截止日期與負責人，並附上原始出處連結。",
					},
				},
			},
			"en": {
				Name:              "Meeting Follow-up Coordinator",
				Role:              "Extract decisions, due dates, and owners from meeting notes and to-dos, with links to original sources.",
				Tags:              []string{"Workflow & Tracking", "Knowledge Base", "Ready to Use", "IM & Docs"},
				Audience:          "Project managers, team leads",
				Deliverables:      "Decisions, action item tracker, unassigned items",
				ModelRequirements: "Requires an enabled, verified model. You can try it right away with the sample input.",
				Instruction:       "Distinguish decisions, suggestions, and commitments, formatted {{preference}}. For each action item, keep the owner, due date, prerequisites, and source reference. Mark missing fields as TBD. When updates arrive, modify only the affected items. Prefer existing attachments, authorized data, and default definitions. Complete the task directly when sufficient information is available, and mark missing fields as unknown.",
				Parameters: map[string]TemplateParamCopy{
					"preference": {
						Label:   "Report Format",
						Default: "grouped by owner",
					},
				},
				Packages: map[string]TemplatePackageCopy{
					"core": {
						Name:        "Core Delivery",
						Description: "Extract decisions, due dates, and owners from meeting notes and to-dos, with links to original sources.",
					},
					"feishu": {
						Name:        "Feishu Docs",
						Description: "Uses app credentials or user authorization for read-only search and retrieval of authorized Feishu documents.",
					},
					"tencent_meeting": {
						Name:        "Tencent Meeting Minutes",
						Description: "Uses a personal Tencent Meeting token to look up completed meetings, recordings, and AI minutes.",
					},
					"dingtalk": {
						Name:        "DingTalk To-Dos",
						Description: "Connects via a dedicated DingTalk MCP Marketplace service URL to query to-dos by criteria.",
					},
				},
				Examples: map[string]TemplateExampleCopy{
					"first_task": {
						Title:  "First Try",
						Text:   "The pilot is set for Tuesday. Alex will send the quote on Friday, and Sam will schedule the launch after receiving it. Customer training was also mentioned. Organize a post-meeting follow-up sheet.",
						Output: "Decision: Pilot on Tuesday. Alex | Deliver quote on Friday. Sam | Schedule launch after quote arrives, date TBD. Customer training | Owner unassigned, date TBD.",
					},
					"try_feishu": {
						Title:  "Feishu Docs",
						Text:   "Summarize the finalized decisions from our Feishu project docs with links to the original passages.",
						Output: "Extract decisions, due dates, and owners from meeting notes and to-dos, with links to original sources.",
					},
					"try_tencent_meeting": {
						Title:  "Tencent Meeting Minutes",
						Text:   "Compile action items and owners from recently completed meetings.",
						Output: "Extract decisions, due dates, and owners from meeting notes and to-dos, with links to original sources.",
					},
					"try_dingtalk": {
						Title:  "DingTalk To-Dos",
						Text:   "List to-dos due today and overdue items, grouped by owner.",
						Output: "Extract decisions, due dates, and owners from meeting notes and to-dos, with links to original sources.",
					},
				},
			},
			"ja": {
				Name:              "会議フォローアップ担当",
				Role:              "議事録や ToDo から決定事項・期限・担当者を抽出し、原文リンク付きで整理します。",
				Tags:              []string{"業務フォロー", "ナレッジ蓄積", "すぐ使える", "IM・ドキュメント"},
				Audience:          "プロジェクトマネージャー、チームリーダー",
				Deliverables:      "決定事項一覧、アクションアイテム管理表、未割当項目",
				ModelRequirements: "有効化かつ検証済みのモデルが必要です。サンプル入力ですぐに試用できます。",
				Instruction:       "決定事項・提案・コミットメントを区別し、{{preference}}で整理してください。各アクションアイテムには担当者・期限・前提条件・参照元を保持し、未確定項目は未定と明記します。更新が入った場合は該当項目のみ修正してください。既存の添付ファイル・許可済みデータ・デフォルト定義を優先し、情報が十分であれば直接完了させ、不足項目は不明と記載してください。",
				Parameters: map[string]TemplateParamCopy{
					"preference": {
						Label:   "レポート形式",
						Default: "担当者別にグループ化",
					},
				},
				Packages: map[string]TemplatePackageCopy{
					"core": {
						Name:        "コアデリバリー",
						Description: "議事録や ToDo から決定事項・期限・担当者を抽出し、原文リンク付きで整理します。",
					},
					"feishu": {
						Name:        "Feishu Docs",
						Description: "アプリ認証またはユーザー認可を用いて、許可された Feishu ドキュメントを検索・読み取り専用で取得します。",
					},
					"tencent_meeting": {
						Name:        "Tencent Meeting 議事録",
						Description: "個人の Tencent Meeting トークンを使い、終了済み会議・録画・AI 議事録を照会します。",
					},
					"dingtalk": {
						Name:        "DingTalk ToDo",
						Description: "DingTalk MCP マーケットの専用サービス URL に接続し、条件別に ToDo を照会します。",
					},
				},
				Examples: map[string]TemplateExampleCopy{
					"first_task": {
						Title:  "初回トライアル",
						Text:   "パイロットは火曜日に決定。佐藤が金曜日に見積書を提出し、鈴木は受領後にリリース日程を調整します。顧客トレーニングの必要性も挙がりました。会議後のフォロー表をまとめてください。",
						Output: "決定事項：火曜日にパイロット実施。佐藤：金曜日に見積書提出。鈴木：見積受領後にリリース日程調整（期限未定）。顧客トレーニング：担当者未定・期限未定。",
					},
					"try_feishu": {
						Title:  "Feishu Docs",
						Text:   "Feishu のプロジェクトドキュメントから確定済みの決定事項を原文リンク付きで要約してください。",
						Output: "議事録や ToDo から決定事項・期限・担当者を抽出し、原文リンク付きで整理します。",
					},
					"try_tencent_meeting": {
						Title:  "Tencent Meeting 議事録",
						Text:   "直近で終了した会議からアクションアイテムと担当者を整理してください。",
						Output: "議事録や ToDo から決定事項・期限・担当者を抽出し、原文リンク付きで整理します。",
					},
					"try_dingtalk": {
						Title:  "DingTalk ToDo",
						Text:   "本日期限および期限超過の ToDo を担当者別に一覧化してください。",
						Output: "議事録や ToDo から決定事項・期限・担当者を抽出し、原文リンク付きで整理します。",
					},
				},
			},
			"ar": {
				Name:              "منسق متابعة الاجتماعات",
				Role:              "استخلاص القرارات والمواعيد النهائية والمسؤولين من محاضر الاجتماعات وقوائم المهام مع إرفاق روابط المصادر الأصلية.",
				Tags:              []string{"متابعة سير العمل", "قاعدة المعرفة", "جاهز للاستخدام", "المراسلة والمستندات"},
				Audience:          "مديرو المشاريع، وقادة الفرق",
				Deliverables:      "قائمة القرارات، وجدول متابعة بنود العمل، والمهام غير المسندة",
				ModelRequirements: "يتطلب تفعيل نموذج تم التحقق منه. يمكنك التجربة فورًا باستخدام بيانات المثال.",
				Instruction:       "ميّز بين القرارات والمقترحات والالتزامات، ونظّمها بصيغة {{preference}}. احتفظ في كل بند عمل بالمسؤول والموعد النهائي والمتطلبات المسبقة والمرجع الأصلي، ووسم الحقول الناقصة بأنها قيد التحديد. عند وصول تحديثات، عدّل البنود المتأثرة فقط. اعتمد أولاً على المرفقات المتاحة والبيانات المصرح بها والتعريفات الافتراضية؛ وأكمل المهمة مباشرة عند توفر معلومات كافية، مع وسم الحقول الناقصة بأنها غير معروفة.",
				Parameters: map[string]TemplateParamCopy{
					"preference": {
						Label:   "صيغة التقرير",
						Default: "مجمّع حسب المسؤول",
					},
				},
				Packages: map[string]TemplatePackageCopy{
					"core": {
						Name:        "التسليم الأساسي",
						Description: "استخلاص القرارات والمواعيد النهائية والمسؤولين من محاضر الاجتماعات وقوائم المهام مع إرفاق روابط المصادر الأصلية.",
					},
					"feishu": {
						Name:        "مستندات Feishu",
						Description: "يستخدم بيانات اعتماد التطبيق أو تفويض المستخدم للبحث والقراءة فقط في مستندات Feishu المصرح بها.",
					},
					"tencent_meeting": {
						Name:        "محاضر Tencent Meeting",
						Description: "يستخدم رمز Tencent Meeting الشخصي للاستعلام عن الاجتماعات المنتهية والتسجيلات والملخصات الذكية.",
					},
					"dingtalk": {
						Name:        "مهام DingTalk",
						Description: "يتصل عبر رابط خدمة MCP المخصص للمهام من سوق DingTalk للاستعلام عن المهام وفق المعايير.",
					},
				},
				Examples: map[string]TemplateExampleCopy{
					"first_task": {
						Title:  "التجربة الأولى",
						Text:   "تقرر بدء التجربة يوم الثلاثاء. سيقدم طارق عرض السعر يوم الجمعة، وستقوم سارة بجدولة الإطلاق بعد استلام عرض السعر. كما طُرحت الحاجة إلى تدريب العملاء. يرجى إعداد جدول متابعة ما بعد الاجتماع.",
						Output: "القرار: بدء التجربة يوم الثلاثاء. طارق: تسليم عرض السعر يوم الجمعة. سارة: جدولة الإطلاق بعد وصول عرض السعر (الموعد قيد التحديد). تدريب العملاء: المسؤول غير محدد، الموعد قيد التحديد.",
					},
					"try_feishu": {
						Title:  "مستندات Feishu",
						Text:   "لخّص القرارات المعتمدة في مستندات المشروع على Feishu مع إرفاق روابط الفقرات الأصلية.",
						Output: "استخلاص القرارات والمواعيد النهائية والمسؤولين من محاضر الاجتماعات وقوائم المهام مع إرفاق روابط المصادر الأصلية.",
					},
					"try_tencent_meeting": {
						Title:  "محاضر Tencent Meeting",
						Text:   "اجمع بنود العمل والمسؤولين عنها من الاجتماعات المنتهية مؤخرًا.",
						Output: "استخلاص القرارات والمواعيد النهائية والمسؤولين من محاضر الاجتماعات وقوائم المهام مع إرفاق روابط المصادر الأصلية.",
					},
					"try_dingtalk": {
						Title:  "مهام DingTalk",
						Text:   "اعرض المهام المستحقة اليوم والمهام المتأخرة، مجمّعة حسب المسؤول.",
						Output: "استخلاص القرارات والمواعيد النهائية والمسؤولين من محاضر الاجتماعات وقوائم المهام مع إرفاق روابط المصادر الأصلية.",
					},
				},
			},
		},
	},
	"customer-followup": {
		Locales: map[string]TemplateLocaleCopy{
			"zh-tw": {
				Name:              "客戶跟進助理",
				Role:              "從既有記錄整理跟進簡報、停滯商機與客戶拜訪路線。",
				Tags:              []string{"流程追蹤", "人工簽核", "開箱即用", "CRM與地圖"},
				Audience:          "業務銷售、客戶成功團隊",
				Deliverables:      "客戶跟進卡、訊息草稿、待核實問題",
				ModelRequirements: "需啟用一個已驗證的模型。首次試用可直接使用範例資料。",
				Instruction:       "以 {{preference}} 語氣起草訊息。清楚區分客戶明確需求、未核實假設與下一步行動，切勿承諾未在原始資料中確認的功能、報價或上線日期。所有對外訊息草稿均須先交由使用者確認後再送出。優先採用現有附件、獲授權資料與預設口徑；資訊充分時直接完成，缺少欄位標註為未知。",
				Parameters: map[string]TemplateParamCopy{
					"preference": {
						Label:   "語氣風格",
						Default: "簡潔專業",
					},
				},
				Packages: map[string]TemplatePackageCopy{
					"core": {
						Name:        "基礎交付",
						Description: "從既有記錄整理跟進簡報、停滯商機與客戶拜訪路線。",
					},
					"fxiaoke": {
						Name:        "紛享銷客 CRM",
						Description: "使用企業提供的 MCP 服務端點與授權，唯讀查詢商機、客戶與跟進記錄。",
					},
					"amap": {
						Name:        "高德地圖",
						Description: "輸入高德 Web 服務金鑰，查詢門市位置、距離與拜訪路線。",
					},
				},
				Examples: map[string]TemplateExampleCopy{
					"first_task": {
						Title:  "首次試用",
						Text:   "客戶想先讓 5 人試用，最關心權限隔離，預算等下月簽核。請幫我撰寫會後訊息與下次通話的兩個確認問題。",
						Output: "草稿：建議先安排一次權限隔離驗證，再敲定 5 人試用範圍。待問：試點需要驗證哪些角色邊界？下月預算評審預計安排在哪一天？",
					},
					"try_fxiaoke": {
						Title:  "紛享銷客 CRM",
						Text:   "整理兩週內沒有跟進記錄的商機，並列出最後一次聯繫時間。",
						Output: "從既有記錄整理跟進簡報、停滯商機與客戶拜訪路線。",
					},
					"try_amap": {
						Title:  "高德地圖",
						Text:   "計算上海虹橋火車站到上海國際會議中心的駕車里程，並附路線概覽。",
						Output: "從既有記錄整理跟進簡報、停滯商機與客戶拜訪路線。",
					},
				},
			},
			"en": {
				Name:              "Customer Follow-up Assistant",
				Role:              "Compile follow-up briefs, stalled opportunities, and customer visit routes from existing records.",
				Tags:              []string{"Workflow & Tracking", "Human Approval", "Ready to Use", "CRM & Maps"},
				Audience:          "Sales and customer success teams",
				Deliverables:      "Customer follow-up card, message draft, open questions to verify",
				ModelRequirements: "Requires an enabled, verified model. You can try it right away with the sample input.",
				Instruction:       "Draft messages with a {{preference}} tone. Separate explicit customer requirements, unverified assumptions, and next steps. Do not promise features, pricing, or launch dates that are not confirmed in the source material. Hand off all drafts for user confirmation before sending. Prefer existing attachments, authorized data, and default definitions. Complete the task directly when sufficient information is available, and mark missing fields as unknown.",
				Parameters: map[string]TemplateParamCopy{
					"preference": {
						Label:   "Tone of Voice",
						Default: "concise and professional",
					},
				},
				Packages: map[string]TemplatePackageCopy{
					"core": {
						Name:        "Core Delivery",
						Description: "Compile follow-up briefs, stalled opportunities, and customer visit routes from existing records.",
					},
					"fxiaoke": {
						Name:        "Fxiaoke CRM",
						Description: "Uses your organization's MCP endpoint and authorization for read-only queries on accounts, opportunities, and follow-up logs.",
					},
					"amap": {
						Name:        "Amap",
						Description: "Enter an Amap Web Service API key to look up store locations, distances, and visit routes.",
					},
				},
				Examples: map[string]TemplateExampleCopy{
					"first_task": {
						Title:  "First Try",
						Text:   "The customer wants a 5-seat pilot first, cares most about permission isolation, and expects budget approval next month. Draft a follow-up message and two questions for our next call.",
						Output: "Draft: Recommend scheduling a permission-isolation walkthrough first, then finalizing the 5-seat pilot scope. Questions to ask: Which role boundaries need verification during the pilot? What date is next month's budget review?",
					},
					"try_fxiaoke": {
						Title:  "Fxiaoke CRM",
						Text:   "List opportunities with no follow-up activity in the past two weeks, along with the last contact timestamp.",
						Output: "Compile follow-up briefs, stalled opportunities, and customer visit routes from existing records.",
					},
					"try_amap": {
						Title:  "Amap",
						Text:   "Calculate the driving distance from Shanghai Hongqiao Railway Station to Shanghai International Convention Center, with a route overview.",
						Output: "Compile follow-up briefs, stalled opportunities, and customer visit routes from existing records.",
					},
				},
			},
			"ja": {
				Name:              "顧客フォローアップアシスタント",
				Role:              "既存の記録から顧客フォローブリーフ、停滞商談、訪問ルートを整理します。",
				Tags:              []string{"業務フォロー", "人の承認", "すぐ使える", "CRM・地図"},
				Audience:          "営業チーム、カスタマーサクセスチーム",
				Deliverables:      "顧客フォローカード、連絡メッセージ下書き、確認すべき質問リスト",
				ModelRequirements: "有効化かつ検証済みのモデルが必要です。サンプル入力ですぐに試用できます。",
				Instruction:       "{{preference}}のトーンでメッセージ下書きを作成してください。顧客の明確な要望、未確認の前提、次のアクションを分けて整理し、元資料で確認されていない機能・価格・提供時期は確約しないでください。すべての送信下書きは送信前に人の確認へ回します。既存の添付ファイル・許可済みデータ・デフォルト定義を優先し、情報が十分であれば直接完了させ、不足項目は不明と記載してください。",
				Parameters: map[string]TemplateParamCopy{
					"preference": {
						Label:   "文体・トーン",
						Default: "簡潔かつ丁寧でプロフェッショナル",
					},
				},
				Packages: map[string]TemplatePackageCopy{
					"core": {
						Name:        "コアデリバリー",
						Description: "既存の記録から顧客フォローブリーフ、停滞商談、訪問ルートを整理します。",
					},
					"fxiaoke": {
						Name:        "Fxiaoke CRM",
						Description: "企業の MCP エンドポイントと認可設定を用い、顧客・商談・フォロー履歴を読み取り専用で照会します。",
					},
					"amap": {
						Name:        "Amap（高徳地図）",
						Description: "Amap Web Service API Key を設定し、店舗位置・距離・訪問ルートを検索します。",
					},
				},
				Examples: map[string]TemplateExampleCopy{
					"first_task": {
						Title:  "初回トライアル",
						Text:   "顧客はまず5名でのパイロット導入を希望しており、権限分離を最も重視しています。予算承認は来月の見込みです。フォローメッセージ下書きと次回打ち合わせで確認すべき2つの質問を作成してください。",
						Output: "下書き：まず権限分離の検証ミーティングを実施し、その上で5名パイロットの範囲を確定することを提案します。確認事項：1. パイロットで検証が必要なロール境界は何か？ 2. 来月の予算承認会議はいつ予定されているか？",
					},
					"try_fxiaoke": {
						Title:  "Fxiaoke CRM",
						Text:   "直近2週間フォロー履歴のない商談と最終連絡日時を一覧化してください。",
						Output: "既存の記録から顧客フォローブリーフ、停滞商談、訪問ルートを整理します。",
					},
					"try_amap": {
						Title:  "Amap（高徳地図）",
						Text:   "上海虹橋駅から上海国際会議中心までの車での走行距離とルート概要を算出してください。",
						Output: "既存の記録から顧客フォローブリーフ、停滞商談、訪問ルートを整理します。",
					},
				},
			},
			"ar": {
				Name:              "مساعد متابعة العملاء",
				Role:              "إعداد ملخصات المتابعة ورصد الفرص البيعية المتوقفة ومسارات زيارة العملاء من السجلات الحالية.",
				Tags:              []string{"متابعة سير العمل", "موافقة بشرية", "جاهز للاستخدام", "CRM والخرائط"},
				Audience:          "فرق المبيعات ونجاح العملاء",
				Deliverables:      "بطاقة متابعة العميل، ومسودة رسالة، وأسئلة مفتوحة للتحقق",
				ModelRequirements: "يتطلب تفعيل نموذج تم التحقق منه. يمكنك التجربة فورًا باستخدام بيانات المثال.",
				Instruction:       "صُغ الرسائل بنبرة {{preference}}. افصل بوضوح بين متطلبات العميل الصريحة والافتراضات غير المؤكدة والخطوات التالية، ولا تَعِد بأي ميزات أو أسعار أو مواعيد إطلاق غير مؤكدة في المواد الأصلية. احرص على عرض جميع المسودات على المستخدم للتأكيد قبل الإرسال. اعتمد أولاً على المرفقات المتاحة والبيانات المصرح بها والتعريفات الافتراضية؛ وأكمل المهمة مباشرة عند توفر معلومات كافية، مع وسم الحقول الناقصة بأنها غير معروفة.",
				Parameters: map[string]TemplateParamCopy{
					"preference": {
						Label:   "أسلوب ونبرة الخطاب",
						Default: "موجز ومهني",
					},
				},
				Packages: map[string]TemplatePackageCopy{
					"core": {
						Name:        "التسليم الأساسي",
						Description: "إعداد ملخصات المتابعة ورصد الفرص البيعية المتوقفة ومسارات زيارة العملاء من السجلات الحالية.",
					},
					"fxiaoke": {
						Name:        "Fxiaoke CRM",
						Description: "يستخدم نقطة نهاية MCP وتفويض المؤسسة للاستعلام للقراءة فقط عن العملاء والفرص البيعية وسجلات المتابعة.",
					},
					"amap": {
						Name:        "خرائط Amap",
						Description: "أدخل مفتاح خدمة الويب لـ Amap للاستعلام عن مواقع المتاجر والمسافات ومسارات الزيارة.",
					},
				},
				Examples: map[string]TemplateExampleCopy{
					"first_task": {
						Title:  "التجربة الأولى",
						Text:   "يرغب العميل في بدء تجربة لـ 5 مستخدمين أولاً، وأكثر ما يهمه عزل الصلاحيات، ومن المتوقع اعتماد الميزانية الشهر المقبل. اكتب رسالة متابعة وسؤالين للمكالمة القادمة.",
						Output: "المسودة: نوصي بتحديد جلسة للتحقق من عزل الصلاحيات أولاً، ثم اعتماد نطاق التجربة لـ 5 مستخدمين. أسئلة مقترحة: ما حدود الأدوار المطلوب التحقق منها خلال التجربة؟ وما الموعد المتوقع لمراجعة الميزانية الشهر المقبل؟",
					},
					"try_fxiaoke": {
						Title:  "Fxiaoke CRM",
						Text:   "اعرض الفرص البيعية التي لم تسجل أي متابعة خلال الأسبوعين الماضيين مع تاريخ آخر تواصل.",
						Output: "إعداد ملخصات المتابعة ورصد الفرص البيعية المتوقفة ومسارات زيارة العملاء من السجلات الحالية.",
					},
					"try_amap": {
						Title:  "خرائط Amap",
						Text:   "احسب مسافة القيادة من محطة قطار شنغهاي هونغتشياو إلى مركز شنغهاي الدولي للمؤتمرات مع نظرة عامة على المسار.",
						Output: "إعداد ملخصات المتابعة ورصد الفرص البيعية المتوقفة ومسارات زيارة العملاء من السجلات الحالية.",
					},
				},
			},
		},
	},
	"content-editor": {
		Locales: map[string]TemplateLocaleCopy{
			"zh-tw": {
				Name:              "內容營運編輯",
				Role:              "以公開資料產出競品對照與微信公眾號、企業微信、電子郵件成稿，並依上傳素材剪輯短影音。",
				Tags:              []string{"文案創作", "多管道分發", "聯網與行情", "多模態生成"},
				Audience:          "營運團隊、產品行銷團隊",
				Deliverables:      "群組公告、文章開頭、簡報話術、剪輯成片",
				ModelRequirements: "需啟用一個已驗證的模型。首次試用可直接使用範例資料。",
				Instruction:       "以 {{preference}} 風格撰寫，僅使用輸入資料已確認的事實。依不同發佈管道調整切角，並檢查字數、行動呼籲與用語一致。依回饋修訂時，僅修改指定版本。優先採用現有附件、獲授權資料與預設口徑；資訊充分時直接完成，缺少欄位標註為未知。",
				Parameters: map[string]TemplateParamCopy{
					"preference": {
						Label:   "品牌語調",
						Default: "清晰克制",
					},
				},
				Packages: map[string]TemplatePackageCopy{
					"core": {
						Name:        "基礎交付",
						Description: "整理競品資料與多管道文案，剪輯影片片段並將圖片與配樂合成為 MP4。",
					},
					"exa": {
						Name:        "Exa 公開資料檢索",
						Description: "檢索公開網頁並回傳來源連結，匿名存取受供應商限流限制。",
					},
					"zhipu": {
						Name:        "智譜聯網搜尋",
						Description: "使用支援聯網搜尋 MCP 的 GLM Coding Plan API Key。",
					},
				},
				Examples: map[string]TemplateExampleCopy{
					"first_task": {
						Title:  "首次試用",
						Text:   "我們剛上線任務回報與執行過程檢視功能。請撰寫一則 80 字以內的客戶群公告、一段文章開頭與三句產品示範話術。",
						Output: "群組公告：任務完成後，回到原對話查看摘要，點選「檢視任務」即可查看每一步執行過程。\n文章開頭：交給 AI 員工的任務目前進度到哪了？現在可以直接在原對話追蹤完整進度。\n示範話術：先指派任務。回對話看回報。點開任務檢視完整軌跡。",
					},
					"try_exa": {
						Title:  "Exa 公開資料檢索",
						Text:   "調研主流協作辦公產品的企業版功能，並提供可核對的公開資料來源。",
						Output: "以公開資料產出競品對照與微信公眾號、企業微信、電子郵件成稿。",
					},
					"try_zhipu": {
						Title:  "智譜聯網搜尋",
						Text:   "檢索近期企業數位辦公公告，整理三則附出處的簡報。",
						Output: "以公開資料產出競品對照與微信公眾號、企業微信、電子郵件成稿。",
					},
				},
			},
			"en": {
				Name:              "Content Operations Editor",
				Role:              "Turn public sources into competitor comparisons and drafts for WeChat Official Accounts, WeCom, and email, and edit short videos from uploaded assets.",
				Tags:              []string{"Copywriting", "Multi-Channel", "Web & Market Data", "Image & Video AI"},
				Audience:          "Operations, product marketing",
				Deliverables:      "Group announcement, article intro, demo talking points, edited video",
				ModelRequirements: "Requires an enabled, verified model. You can try it right away with the sample input.",
				Instruction:       "Write in a {{preference}} style, using only facts confirmed in the input. Tailor the angle for each channel and verify word count, call to action, and terminology. When revising from feedback, edit only the requested version. Prefer existing attachments, authorized data, and default definitions. Complete the task directly when sufficient information is available, and mark missing fields as unknown.",
				Parameters: map[string]TemplateParamCopy{
					"preference": {
						Label:   "Brand Voice",
						Default: "clear and restrained",
					},
				},
				Packages: map[string]TemplatePackageCopy{
					"core": {
						Name:        "Core Delivery",
						Description: "Organize competitor research and multi-channel copy, trim video clips, and combine images and audio into MP4 exports.",
					},
					"exa": {
						Name:        "Exa Web Search",
						Description: "Searches public web pages with source links; anonymous access is subject to provider rate limits.",
					},
					"zhipu": {
						Name:        "Zhipu Web Search",
						Description: "Uses a GLM Coding Plan API key enabled for web-search MCP access.",
					},
				},
				Examples: map[string]TemplateExampleCopy{
					"first_task": {
						Title:  "First Try",
						Text:   "We just launched task result reports and execution trace views. Write a customer group announcement under 40 words, an article opening paragraph, and three short demo talking points.",
						Output: "Announcement: Once a task finishes, check the summary back in the original thread and click \"View Task\" to inspect every step.\nArticle intro: Ever wonder how far along your AI employee is on a delegated task? You can now track progress straight from the original conversation.\nDemo: Delegate the task. Review the summary in chat. Open the task to inspect the full trace.",
					},
					"try_exa": {
						Title:  "Exa Web Search",
						Text:   "Research enterprise edition features of major collaborative workspace tools in China and provide verifiable public sources.",
						Output: "Turn public sources into competitor comparisons and drafts for WeChat Official Accounts, WeCom, and email.",
					},
					"try_zhipu": {
						Title:  "Zhipu Web Search",
						Text:   "Search recent enterprise digital workplace announcements and compile three source-backed briefs.",
						Output: "Turn public sources into competitor comparisons and drafts for WeChat Official Accounts, WeCom, and email.",
					},
				},
			},
			"ja": {
				Name:              "コンテンツ運用エディター",
				Role:              "公開情報から競合比較や WeChat 公式アカウント・WeCom・メール向け原稿を作成し、アップロード素材からショート動画を編集します。",
				Tags:              []string{"コピーライティング", "マルチチャネル配信", "Web・市況データ", "画像・動画生成AI"},
				Audience:          "運用担当、プロダクトマーケティング担当",
				Deliverables:      "グループ告知文、記事導入文、デモ用トークスクリプト、編集済み動画",
				ModelRequirements: "有効化かつ検証済みのモデルが必要です。サンプル入力ですぐに試用できます。",
				Instruction:       "{{preference}}のスタイルで、入力資料で確認できた事実のみを基に執筆してください。チャネルごとに切り口を調整し、文字数・行動喚起・用語の統一を確認します。フィードバックによる修正時は依頼されたバージョンのみ編集してください。既存の添付ファイル・許可済みデータ・デフォルト定義を優先し、情報が十分であれば直接完了させ、不足項目は不明と記載してください。",
				Parameters: map[string]TemplateParamCopy{
					"preference": {
						Label:   "ブランドトーン",
						Default: "明快で落ち着いた表現",
					},
				},
				Packages: map[string]TemplatePackageCopy{
					"core": {
						Name:        "コアデリバリー",
						Description: "競合調査とマルチチャネル向け原稿を整理し、動画クリップのカット編集や画像・音声の MP4 書き出しを行います。",
					},
					"exa": {
						Name:        "Exa Web 検索",
						Description: "出典リンク付きで公開 Web ページを検索します（匿名利用時は提供元のレート制限が適用されます）。",
					},
					"zhipu": {
						Name:        "Zhipu Web 検索",
						Description: "Web 検索 MCP 対応の GLM Coding Plan API Key を使用して最新情報を検索します。",
					},
				},
				Examples: map[string]TemplateExampleCopy{
					"first_task": {
						Title:  "初回トライアル",
						Text:   "タスク結果レポートと実行トレース表示をリリースしました。80文字以内の顧客グループ告知、記事の導入文、3つの短いデモ説明文を作成してください。",
						Output: "グループ告知：タスク完了後、元の会話で結果サマリーを確認し、「タスクを表示」から全ステップを追跡できます。\n記事導入：AI 社員に任せたタスクが今どこまで進んでいるか気になりませんか？これからは元の会話から直接進捗を追跡できます。\nデモ：タスクを依頼する。会話で結果サマリーを確認する。タスクを開いて全実行ログを検証する。",
					},
					"try_exa": {
						Title:  "Exa Web 検索",
						Text:   "主要なエンタープライズ向けコラボレーションツールの法人版機能を調査し、検証可能な公開出典を添えてまとめてください。",
						Output: "公開情報から競合比較や WeChat 公式アカウント・WeCom・メール向け原稿を作成します。",
					},
					"try_zhipu": {
						Title:  "Zhipu Web 検索",
						Text:   "最近のエンタープライズ向けデジタルワークプレイス発表を検索し、出典付きブリーフを3件まとめてください。",
						Output: "公開情報から競合比較や WeChat 公式アカウント・WeCom・メール向け原稿を作成します。",
					},
				},
			},
			"ar": {
				Name:              "محرر عمليات المحتوى",
				Role:              "تحويل المصادر العامة إلى مقارنات للمنافسين ومسودات لحسابات WeChat الرسمية وWeCom والبريد الإلكتروني، ومونتاج مقاطع فيديو قصيرة من المواد المرفوعة.",
				Tags:              []string{"كتابة المحتوى", "متعدد القنوات", "الويب وبيانات السوق", "ذكاء الصور والفيديو"},
				Audience:          "فرق التشغيل وتسويق المنتجات",
				Deliverables:      "إعلان للمجموعة، ومقدمة مقال، ونقاط عرض توضيحي، وفيديو ممنتج",
				ModelRequirements: "يتطلب تفعيل نموذج تم التحقق منه. يمكنك التجربة فورًا باستخدام بيانات المثال.",
				Instruction:       "اكتب بأسلوب {{preference}} مع الاعتماد فقط على الحقائق المؤكدة في المدخلات. كيّف زاوية الطرح لكل قناة وتحقق من عدد الكلمات والدعوة إلى الإجراء واتساق المصطلحات. عند المراجعة بناءً على الملاحظات، عدّل النسخة المطلوبة فقط. اعتمد أولاً على المرفقات المتاحة والبيانات المصرح بها والتعريفات الافتراضية؛ وأكمل المهمة مباشرة عند توفر معلومات كافية، مع وسم الحقول الناقصة بأنها غير معروفة.",
				Parameters: map[string]TemplateParamCopy{
					"preference": {
						Label:   "نبرة العلامة التجارية",
						Default: "واضحة ومتزنة",
					},
				},
				Packages: map[string]TemplatePackageCopy{
					"core": {
						Name:        "التسليم الأساسي",
						Description: "تنظيم أبحاث المنافسين ومحتوى القنوات المتعددة، وقص مقاطع الفيديو ودمج الصور والصوت لإنتاج ملفات MP4.",
					},
					"exa": {
						Name:        "بحث Exa العام",
						Description: "يبحث في صفحات الويب العامة ويعيد روابط المصادر؛ ويخضع الوصول المجهول لحدود المعدل لدى المزود.",
					},
					"zhipu": {
						Name:        "بحث Zhipu عبر الإنترنت",
						Description: "يستخدم مفتاح GLM Coding Plan API المفعّل للوصول إلى MCP للبحث عبر الإنترنت.",
					},
				},
				Examples: map[string]TemplateExampleCopy{
					"first_task": {
						Title:  "التجربة الأولى",
						Text:   "أطلقنا للتو تقارير نتائج المهام وعرض سجل تتبع التنفيذ. اكتب إعلانًا لمجموعة العملاء بأقل من 40 كلمة، وفقرة افتتاحية لمقال، وثلاث نقاط قصيرة للعرض التوضيحي.",
						Output: "إعلان المجموعة: فور انتهاء المهمة، راجع الملخص في المحادثة الأصلية واضغط على «عرض المهمة» لاستعراض كل خطوة.\nمقدمة المقال: هل تساءلت يومًا أين وصلت المهمة التي كلّفت بها موظف الذكاء الاصطناعي؟ يمكنك الآن تتبع التقدم مباشرة من المحادثة الأصلية.\nالعرض التوضيحي: كلّف بالمهمة. راجع الملخص في المحادثة. افتح المهمة لمعاينة مسار التنفيذ الكامل.",
					},
					"try_exa": {
						Title:  "بحث Exa العام",
						Text:   "ابحث عن ميزات الإصدار المؤسسي لأبرز أدوات التعاون المكتبي وقدّم مصادر عامة قابلة للتحقق.",
						Output: "تحويل المصادر العامة إلى مقارنات للمنافسين ومسودات لحسابات WeChat الرسمية وWeCom والبريد الإلكتروني.",
					},
					"try_zhipu": {
						Title:  "بحث Zhipu عبر الإنترنت",
						Text:   "ابحث عن أحدث الإعلانات المتعلقة ببيئات العمل الرقمية للمؤسسات وأعد ثلاثة موجزات موثّقة بالمصادر.",
						Output: "تحويل المصادر العامة إلى مقارنات للمنافسين ومسودات لحسابات WeChat الرسمية وWeCom والبريد الإلكتروني.",
					},
				},
			},
		},
	},
	"feedback-analyst": {
		Locales: map[string]TemplateLocaleCopy{
			"zh-tw": {
				Name:              "使用者回饋分析師",
				Role:              "從客服記錄與既有資料歸納高頻問題，並為已解決案例撰寫 FAQ。",
				Tags:              []string{"情報調研", "知識沉澱", "開箱即用", "IM與文件"},
				Audience:          "產品經理、使用者研究團隊",
				Deliverables:      "回饋證據表、問題分群、訪談提綱",
				ModelRequirements: "需啟用一個已驗證的模型。首次試用可直接使用範例資料。",
				Instruction:       "依 {{preference}} 歸納回饋，保留代表性原話、來源與樣本數。同一使用者的重複回報單獨列出，不虛增計數。區分觀察事實與推論假設，並提出下一輪可驗證的訪談問題。優先採用現有附件、獲授權資料與預設口徑；資訊充分時直接完成，缺少欄位標註為未知。",
				Parameters: map[string]TemplateParamCopy{
					"preference": {
						Label:   "分析視角",
						Default: "優先排序阻礙任務完成的問題",
					},
				},
				Packages: map[string]TemplatePackageCopy{
					"core": {
						Name:        "基礎交付",
						Description: "從客服記錄與既有資料歸納高頻問題，並為已解決案例撰寫 FAQ。",
					},
					"feishu": {
						Name:        "飛書雲端文件",
						Description: "使用應用程式憑證或使用者身分，僅對獲授權文件進行搜尋與唯讀查詢。",
					},
				},
				Examples: map[string]TemplateExampleCopy{
					"first_task": {
						Title:  "首次試用",
						Text:   "三位使用者反映「找不到任務結果」「不知道任務跑完沒」「希望能匯出表格」。請歸類並提出下一輪訪談追問。",
						Output: "2 人提到任務可見性（1 人找結果、1 人查完成狀態）；1 人提出匯出需求。優先追問：指派任務後，您通常會在哪裡確認任務是否已完成？",
					},
					"try_feishu": {
						Title:  "飛書雲端文件",
						Text:   "從授權專案文件中整理近期使用者回饋，每個主題均附上來源。",
						Output: "從客服記錄與既有資料歸納高頻問題，並為已解決案例撰寫 FAQ。",
					},
				},
			},
			"en": {
				Name:              "User Feedback Analyst",
				Role:              "Synthesize recurring issues from support logs and existing materials, and write FAQs for resolved cases.",
				Tags:              []string{"Research & Intel", "Knowledge Base", "Ready to Use", "IM & Docs"},
				Audience:          "Product managers, user research teams",
				Deliverables:      "Feedback evidence table, issue clusters, interview guide",
				ModelRequirements: "Requires an enabled, verified model. You can try it right away with the sample input.",
				Instruction:       "Group feedback using {{preference}}, preserving verbatim quotes, sources, and sample sizes. List duplicate submissions from the same user separately without inflating counts. Separate observations from hypotheses, and propose verifiable questions for the next research round. Prefer existing attachments, authorized data, and default definitions. Complete the task directly when sufficient information is available, and mark missing fields as unknown.",
				Parameters: map[string]TemplateParamCopy{
					"preference": {
						Label:   "Analysis Lens",
						Default: "prioritize issues that block task completion",
					},
				},
				Packages: map[string]TemplatePackageCopy{
					"core": {
						Name:        "Core Delivery",
						Description: "Synthesize recurring issues from support logs and existing materials, and write FAQs for resolved cases.",
					},
					"feishu": {
						Name:        "Feishu Docs",
						Description: "Uses app credentials or user authorization for read-only search and retrieval of authorized Feishu documents.",
					},
				},
				Examples: map[string]TemplateExampleCopy{
					"first_task": {
						Title:  "First Try",
						Text:   "Three users said: \"I can't find the task result,\" \"I don't know if the task finished,\" and \"I'd like to export a spreadsheet.\" Cluster these and propose a follow-up interview question.",
						Output: "2 users cited task visibility (1 looking for results, 1 checking completion status). 1 user requested exports. Priority follow-up: After delegating a task, where do you look to tell whether it has finished?",
					},
					"try_feishu": {
						Title:  "Feishu Docs",
						Text:   "Summarize recent user feedback from authorized project docs, citing the source for each theme.",
						Output: "Synthesize recurring issues from support logs and existing materials, and write FAQs for resolved cases.",
					},
				},
			},
			"ja": {
				Name:              "ユーザーフィードバックアナリスト",
				Role:              "サポート履歴や既存資料から頻出課題を構造化し、解決済みケースの FAQ を作成します。",
				Tags:              []string{"リサーチ・調査", "ナレッジ蓄積", "すぐ使える", "IM・ドキュメント"},
				Audience:          "プロダクトマネージャー、ユーザーリサーチチーム",
				Deliverables:      "フィードバック根拠表、課題クラスタ一覧、インタビューガイド",
				ModelRequirements: "有効化かつ検証済みのモデルが必要です。サンプル入力ですぐに試用できます。",
				Instruction:       "{{preference}}の観点でフィードバックを分類し、発話の原文・出典・サンプル件数を保持してください。同一ユーザーによる重複投稿は件数を水増しせず分けて記載します。観察事実と仮説を明確に区別し、次回リサーチで検証すべき質問を提案してください。既存の添付ファイル・許可済みデータ・デフォルト定義を優先し、情報が十分であれば直接完了させ、不足項目は不明と記載してください。",
				Parameters: map[string]TemplateParamCopy{
					"preference": {
						Label:   "分析の視点",
						Default: "タスク完了を阻害する課題を優先",
					},
				},
				Packages: map[string]TemplatePackageCopy{
					"core": {
						Name:        "コアデリバリー",
						Description: "サポート履歴や既存資料から頻出課題を構造化し、解決済みケースの FAQ を作成します。",
					},
					"feishu": {
						Name:        "Feishu Docs",
						Description: "アプリ認証またはユーザー認可を用いて、許可された Feishu ドキュメントを検索・読み取り専用で取得します。",
					},
				},
				Examples: map[string]TemplateExampleCopy{
					"first_task": {
						Title:  "初回トライアル",
						Text:   "3名のユーザーから「タスク結果が見つからない」「タスクが完了したか分からない」「表をエクスポートしたい」との声がありました。分類し、次回の追加質問を提案してください。",
						Output: "2名がタスクの可視性に言及（結果探し1名、完了確認1名）。1名がエクスポートを要望。優先質問：タスクを依頼した後、完了したかどうかをどの画面で確認していますか？",
					},
					"try_feishu": {
						Title:  "Feishu Docs",
						Text:   "許可されたプロジェクトドキュメントから最近のユーザーフィードバックをテーマ別・出典付きで要約してください。",
						Output: "サポート履歴や既存資料から頻出課題を構造化し、解決済みケースの FAQ を作成します。",
					},
				},
			},
			"ar": {
				Name:              "محلل ملاحظات المستخدمين",
				Role:              "تجميع المشكلات المتكررة من سجلات الدعم والمواد الحالية وكتابة أسئلة شائعة (FAQ) للحالات التي تم حلها.",
				Tags:              []string{"الأبحاث والمعلومات", "قاعدة المعرفة", "جاهز للاستخدام", "المراسلة والمستندات"},
				Audience:          "مديرو المنتجات، وفرق أبحاث المستخدمين",
				Deliverables:      "جدول أدلة الملاحظات، وتصنيفات المشكلات، ودليل المقابلات",
				ModelRequirements: "يتطلب تفعيل نموذج تم التحقق منه. يمكنك التجربة فورًا باستخدام بيانات المثال.",
				Instruction:       "صنّف الملاحظات وفق {{preference}} مع الحفاظ على الاقتباسات الحرفية والمصادر وحجم العينة. أدرج البلاغات المكررة من المستخدم نفسه بشكل منفصل دون تضخيم الأعداد. افصل بين الملاحظات الواقعية والفرضيات، واقترح أسئلة قابلة للتحقق لجولة البحث التالية. اعتمد أولاً على المرفقات المتاحة والبيانات المصرح بها والتعريفات الافتراضية؛ وأكمل المهمة مباشرة عند توفر معلومات كافية، مع وسم الحقول الناقصة بأنها غير معروفة.",
				Parameters: map[string]TemplateParamCopy{
					"preference": {
						Label:   "منظور التحليل",
						Default: "إعطاء الأولوية للمشكلات التي تعيق إتمام المهام",
					},
				},
				Packages: map[string]TemplatePackageCopy{
					"core": {
						Name:        "التسليم الأساسي",
						Description: "تجميع المشكلات المتكررة من سجلات الدعم والمواد الحالية وكتابة أسئلة شائعة (FAQ) للحالات التي تم حلها.",
					},
					"feishu": {
						Name:        "مستندات Feishu",
						Description: "يستخدم بيانات اعتماد التطبيق أو تفويض المستخدم للبحث والقراءة فقط في مستندات Feishu المصرح بها.",
					},
				},
				Examples: map[string]TemplateExampleCopy{
					"first_task": {
						Title:  "التجربة الأولى",
						Text:   "قال ثلاثة مستخدمين: «لا أجد نتيجة المهمة»، «لا أعرف هل اكتملت المهمة أم لا»، و«أرغب في تصدير جدول بيانات». صنّف هذه الملاحظات واقترح سؤال متابعة للمقابلة القادمة.",
						Output: "أشار مستخدمان إلى وضوح حالة المهمة (أحدهما يبحث عن النتيجة والآخر يتحقق من الاكتمال)، وطلب مستخدم واحد ميزة التصدير. سؤال المتابعة ذو الأولوية: بعد تكليف المهمة، أين تتحقق عادةً لمعرفة ما إذا كانت قد اكتملت؟",
					},
					"try_feishu": {
						Title:  "مستندات Feishu",
						Text:   "لخّص أحدث ملاحظات المستخدمين من مستندات المشروع المصرح بها مع توثيق المصدر لكل موضوع.",
						Output: "تجميع المشكلات المتكررة من سجلات الدعم والمواد الحالية وكتابة أسئلة شائعة (FAQ) للحالات التي تم حلها.",
					},
				},
			},
		},
	},
	"release-assistant": {
		Locales: map[string]TemplateLocaleCopy{
			"zh-tw": {
				Name:              "研發交付助理",
				Role:              "從變更記錄與測試結果產出 PR 審查、風險清單與發布週報。",
				Tags:              []string{"程式研發", "流程追蹤", "定時巡檢", "程式碼與儲存庫"},
				Audience:          "研發負責人、QA 測試、交付經理",
				Deliverables:      "變更摘要、測試覆蓋表、交接清單",
				ModelRequirements: "需啟用一個已驗證的模型。首次試用可直接使用範例資料。",
				Instruction:       "以 {{preference}} 整理使用者可見變更、已覆蓋場景、風險與負責人。所有通過判定皆須對應明確測試記錄；區分缺少證據與測試失敗，對記錄不完整的項目列出最小補充驗證步驟。優先採用現有附件、獲授權資料與預設口徑；資訊充分時直接完成，缺少欄位標註為未知。",
				Parameters: map[string]TemplateParamCopy{
					"preference": {
						Label:   "交接格式",
						Default: "未驗證項目置頂顯示",
					},
				},
				Packages: map[string]TemplatePackageCopy{
					"core": {
						Name:        "基礎交付",
						Description: "從變更記錄與測試結果產出 PR 審查、風險清單與發布週報。",
					},
					"github": {
						Name:        "GitHub",
						Description: "使用個人存取權杖（PAT）或 GitHub OAuth 連線，讀取授權儲存庫的 PR、Issue 與提交；具備寫入權限時可建立 Issue、留言、建立分支與 PR 及推送工作分支。",
					},
				},
				Examples: map[string]TemplateExampleCopy{
					"first_task": {
						Title:  "首次試用",
						Text:   "本次修改了登入逾時與報表匯出。登入回歸已通過，但匯出只測了空表，尚未測試大資料表。請準備發版交接清單。",
						Output: "待驗證：大表匯出，請補測典型大量資料集並核對筆數。登入逾時回歸已通過。空表匯出已有測試記錄，結果待確認。",
					},
					"try_github": {
						Title:  "GitHub",
						Text:   "查詢指定儲存庫本週已合併的 PR，整理使用者可見變更並附上連結。",
						Output: "從變更記錄與測試結果產出 PR 審查、風險清單與發布週報。",
					},
				},
			},
			"en": {
				Name:              "Release Delivery Assistant",
				Role:              "Produce PR reviews, risk checklists, and weekly release reports from changelogs and test results.",
				Tags:              []string{"Coding & Dev", "Workflow & Tracking", "Scheduled Patrol", "Git & Code"},
				Audience:          "Engineering leads, QA, delivery managers",
				Deliverables:      "Change summary, test coverage matrix, handoff checklist",
				ModelRequirements: "Requires an enabled, verified model. You can try it right away with the sample input.",
				Instruction:       "Organize user-visible changes, covered scenarios, risks, and owners with {{preference}}. Every pass verdict must reference an explicit test record. Distinguish missing evidence from failed tests, and list the minimal follow-up verification steps when records are incomplete. Prefer existing attachments, authorized data, and default definitions. Complete the task directly when sufficient information is available, and mark missing fields as unknown.",
				Parameters: map[string]TemplateParamCopy{
					"preference": {
						Label:   "Handoff Format",
						Default: "unverified items pinned at top",
					},
				},
				Packages: map[string]TemplatePackageCopy{
					"core": {
						Name:        "Core Delivery",
						Description: "Produce PR reviews, risk checklists, and weekly release reports from changelogs and test results.",
					},
					"github": {
						Name:        "GitHub",
						Description: "Connect with a personal access token (PAT) or GitHub OAuth to read pull requests, issues, and commits in authorized repositories. With write permission, create issues, add comments, create branches, open pull requests, and push to work branches.",
					},
				},
				Examples: map[string]TemplateExampleCopy{
					"first_task": {
						Title:  "First Try",
						Text:   "This release updates login timeout and report export. Login regression passed; export was only tested with an empty table, not a large dataset. Prepare a release handoff.",
						Output: "Pending verification: Large-table export — run a test with a typical high-volume dataset and verify row counts. Login timeout regression passed. Empty-table export has a test record; result pending confirmation.",
					},
					"try_github": {
						Title:  "GitHub",
						Text:   "Query PRs merged this week in the target repository, summarize user-visible changes, and include links.",
						Output: "Produce PR reviews, risk checklists, and weekly release reports from changelogs and test results.",
					},
				},
			},
			"ja": {
				Name:              "リリースデリバリーアシスタント",
				Role:              "変更履歴やテスト結果から PR レビュー、リスクチェックリスト、週次リリースレポートを作成します。",
				Tags:              []string{"開発・コード", "業務フォロー", "定期巡回", "Git・リポジトリ"},
				Audience:          "開発責任者、QA、デリバリーマネージャー",
				Deliverables:      "変更サマリー、テストカバレッジ表、引き継ぎチェックリスト",
				ModelRequirements: "有効化かつ検証済みのモデルが必要です。サンプル入力ですぐに試用できます。",
				Instruction:       "ユーザー影響のある変更、検証済みシナリオ、リスク、担当者を{{preference}}で整理してください。合格判定には必ず具体的なテスト記録を紐付け、証跡不足とテスト失敗を区別したうえで、記録が不完全な項目は最小限の追加検証手順を示してください。既存の添付ファイル・許可済みデータ・デフォルト定義を優先し、情報が十分であれば直接完了させ、不足項目は不明と記載してください。",
				Parameters: map[string]TemplateParamCopy{
					"preference": {
						Label:   "引き継ぎ形式",
						Default: "未検証項目を先頭に固定表示",
					},
				},
				Packages: map[string]TemplatePackageCopy{
					"core": {
						Name:        "コアデリバリー",
						Description: "変更履歴やテスト結果から PR レビュー、リスクチェックリスト、週次リリースレポートを作成します。",
					},
					"github": {
						Name:        "GitHub",
						Description: "個人アクセストークン（PAT）または GitHub OAuth で連携し、許可済みリポジトリの PR・Issue・コミットを参照します。書き込み権限があれば Issue 作成、コメント、ブランチ・PR 作成、作業ブランチへのプッシュが可能です。",
					},
				},
				Examples: map[string]TemplateExampleCopy{
					"first_task": {
						Title:  "初回トライアル",
						Text:   "今回のリリースではログインタイムアウトとレポート出力を修正しました。ログイン回帰テストは合格していますが、出力は空テーブルのみ確認済みで大容量データは未テストです。リリース引き継ぎ表を作成してください。",
						Output: "要検証：大容量テーブルのエクスポート（代表的な大量データで実行し件数を突合）。ログインタイムアウト回帰テスト：合格。空テーブル出力：テスト記録あり・結果確認待ち。",
					},
					"try_github": {
						Title:  "GitHub",
						Text:   "対象リポジトリで今週マージされた PR を照会し、ユーザー向けの変更点をリンク付きでまとめてください。",
						Output: "変更履歴やテスト結果から PR レビュー、リスクチェックリスト、週次リリースレポートを作成します。",
					},
				},
			},
			"ar": {
				Name:              "مساعد تسليم الإصدارات",
				Role:              "إعداد مراجعات طلبات الدمج (PR) وقوائم المخاطر والتقارير الأسبوعية للإصدارات من سجلات التغييرات ونتائج الاختبارات.",
				Tags:              []string{"البرمجة والتطوير", "متابعة سير العمل", "فحص مجدول", "Git والشيفرة"},
				Audience:          "قادة الهندسة، وضمان الجودة (QA)، ومديرو التسليم",
				Deliverables:      "ملخص التغييرات، ومصفوفة تغطية الاختبارات، وقائمة التسليم",
				ModelRequirements: "يتطلب تفعيل نموذج تم التحقق منه. يمكنك التجربة فورًا باستخدام بيانات المثال.",
				Instruction:       "نظّم التغييرات المرئية للمستخدم والسيناريوهات المغطاة والمخاطر والمسؤولين مع {{preference}}. يجب أن يستند كل حكم بالنجاح إلى سجل اختبار صريح. ميّز بين نقص الأدلة وفشل الاختبار، وحدد الحد الأدنى من خطوات التحقق الإضافية للعناصر ذات السجلات غير المكتملة. اعتمد أولاً على المرفقات المتاحة والبيانات المصرح بها والتعريفات الافتراضية؛ وأكمل المهمة مباشرة عند توفر معلومات كافية، مع وسم الحقول الناقصة بأنها غير معروفة.",
				Parameters: map[string]TemplateParamCopy{
					"preference": {
						Label:   "تنسيق التسليم",
						Default: "تثبيت العناصر غير المتحقّق منها في الأعلى",
					},
				},
				Packages: map[string]TemplatePackageCopy{
					"core": {
						Name:        "التسليم الأساسي",
						Description: "إعداد مراجعات طلبات الدمج (PR) وقوائم المخاطر والتقارير الأسبوعية للإصدارات من سجلات التغييرات ونتائج الاختبارات.",
					},
					"github": {
						Name:        "GitHub",
						Description: "الاتصال عبر رمز الوصول الشخصي (PAT) أو تفويض GitHub OAuth لقراءة طلبات الدمج والمشكلات والالتزامات في المستودعات المصرح بها. ومع صلاحية الكتابة يمكن إنشاء المشكلات وإضافة التعليقات وإنشاء الفروع وفتح طلبات الدمج والدفع إلى فروع العمل.",
					},
				},
				Examples: map[string]TemplateExampleCopy{
					"first_task": {
						Title:  "التجربة الأولى",
						Text:   "يحدّث هذا الإصدار مهلة تسجيل الدخول وتصدير التقارير. نجح اختبار الانحدار لتسجيل الدخول، بينما لم يُختبر التصدير إلا على جدول فارغ ولم يُختبر على مجموعة بيانات كبيرة. يرجى إعداد قائمة تسليم الإصدار.",
						Output: "قيد التحقق: تصدير الجداول الكبيرة، يرجى تشغيل اختبار على مجموعة بيانات كبيرة نموذجية ومطابقة عدد الصفوف. اختبار الانحدار لمهلة تسجيل الدخول: ناجح. تصدير الجدول الفارغ: يوجد سجل اختبار والنتيجة بانتظار التأكيد.",
					},
					"try_github": {
						Title:  "GitHub",
						Text:   "استعلم عن طلبات الدمج (PR) المدمجة هذا الأسبوع في المستودع المحدد، ولخّص التغييرات المرئية للمستخدم مع إرفاق الروابط.",
						Output: "إعداد مراجعات طلبات الدمج (PR) وقوائم المخاطر والتقارير الأسبوعية للإصدارات من سجلات التغييرات ونتائج الاختبارات.",
					},
				},
			},
		},
	},
	"market-reporter": {
		Locales: map[string]TemplateLocaleCopy{
			"zh-tw": {
				Name:              "行情簡報員",
				Role:              "依據實測行情整理最近交易日的指數與自選股簡報。",
				Tags:              []string{"情報調研", "定時巡檢", "開箱即用", "聯網與行情"},
				Audience:          "市場研究、經營管理團隊",
				Deliverables:      "附交易日期、報價時間與來源的指數及個股簡報",
				ModelRequirements: "需要可用的對話模型與背景任務模型。",
				Instruction:       "自主委派背景行情查詢任務，並將核驗後的結果回報至原對話。僅引用本次執行中工具回傳的資料。優先採用現有附件、獲授權資料與預設口徑；資訊充分時直接完成，缺少欄位標註為未知。",
				Packages: map[string]TemplatePackageCopy{
					"core": {
						Name:        "基礎交付",
						Description: "依據實測行情整理最近交易日的指數與自選股簡報。",
					},
					"stock": {
						Name:        "A 股行情快查",
						Description: "社群公開行情來源，提供三大指數與個股快照。免驗證，並附上上游報價時間。",
					},
					"hithink": {
						Name:        "同花順 A 股行情",
						Description: "由工作區提供同花順 API Key，查詢 A 股現價、歷史走勢與財務指標。",
					},
				},
				Examples: map[string]TemplateExampleCopy{
					"try_stock": {
						Title:  "A 股行情快查",
						Text:   "請核對最近一個交易日三大指數的點位、漲跌幅與報價時間，並將簡報發回這裡。",
						Output: "依據實測行情整理最近交易日的指數與自選股簡報。",
					},
					"try_hithink": {
						Title:  "同花順 A 股行情",
						Text:   "請用同花順整理貴州茅台最近五個交易日的走勢，並標明交易日期。",
						Output: "依據實測行情整理最近交易日的指數與自選股簡報。",
					},
				},
			},
			"en": {
				Name:              "Market Brief Reporter",
				Role:              "Compile latest trading-day briefs for stock indices and watchlists using verified market quotes.",
				Tags:              []string{"Research & Intel", "Scheduled Patrol", "Ready to Use", "Web & Market Data"},
				Audience:          "Market research, executive management",
				Deliverables:      "Index and stock briefs with trading dates, timestamps, and sources",
				ModelRequirements: "Requires available chat and background task models.",
				Instruction:       "Autonomously delegate background market-data checks and deliver verified results back to the original conversation. Cite only data returned by tools in this run. Prefer existing attachments, authorized data, and default definitions. Complete the task directly when sufficient information is available, and mark missing fields as unknown.",
				Packages: map[string]TemplatePackageCopy{
					"core": {
						Name:        "Core Delivery",
						Description: "Compile latest trading-day briefs for stock indices and watchlists using verified market quotes.",
					},
					"stock": {
						Name:        "A-Share Quick Quotes",
						Description: "Public community feed providing the three major mainland China stock indices and stock snapshots. No auth required; includes upstream timestamps.",
					},
					"hithink": {
						Name:        "iFinD (Hithink) A-Share Market",
						Description: "Workspace provides a Hithink API key to query A-share spot prices, historical quotes, and financial indicators.",
					},
				},
				Examples: map[string]TemplateExampleCopy{
					"try_stock": {
						Title:  "A-Share Quick Quotes",
						Text:   "Check the levels, daily change percentages, and quote timestamps for the three major mainland China indices on the latest trading day, and post the brief here.",
						Output: "Compile latest trading-day briefs for stock indices and watchlists using verified market quotes.",
					},
					"try_hithink": {
						Title:  "iFinD (Hithink) A-Share Market",
						Text:   "Use Hithink to summarize Kweichow Moutai's price movement over the last five trading days with exact trading dates.",
						Output: "Compile latest trading-day briefs for stock indices and watchlists using verified market quotes.",
					},
				},
			},
			"ja": {
				Name:              "マーケット速報レポーター",
				Role:              "実測の市況データをもとに直近営業日の株価指数と注目銘柄ブリーフを整理します。",
				Tags:              []string{"リサーチ・調査", "定期巡回", "すぐ使える", "Web・市況データ"},
				Audience:          "マーケットリサーチ担当、経営陣",
				Deliverables:      "取引日・取得時刻・出典付きの指数および銘柄ブリーフ",
				ModelRequirements: "利用可能な会話用モデルとバックグラウンドタスク用モデルが必要です。",
				Instruction:       "バックグラウンドでの市況照会タスクを自律的に委任し、検証済みデータを元の会話へ報告してください。本実行でツールが返した数値のみを引用します。既存の添付ファイル・許可済みデータ・デフォルト定義を優先し、情報が十分であれば直接完了させ、不足項目は不明と記載してください。",
				Packages: map[string]TemplatePackageCopy{
					"core": {
						Name:        "コアデリバリー",
						Description: "実測の市況データをもとに直近営業日の株価指数と注目銘柄ブリーフを整理します。",
					},
					"stock": {
						Name:        "中国A株クイック市況",
						Description: "中国本土の主要3指数と個別銘柄スナップショットを提供する公開フィードです。認証不要で配信元の時刻が付与されます。",
					},
					"hithink": {
						Name:        "iFinD（Hithink）A株マーケット",
						Description: "ワークスペースの Hithink API Key を用いて、A株の現在値・過去推移・財務指標を照会します。",
					},
				},
				Examples: map[string]TemplateExampleCopy{
					"try_stock": {
						Title:  "中国A株クイック市況",
						Text:   "直近営業日の中国本土主要3指数の終値・前日比騰落率・取得時刻を確認し、この会話へブリーフを投稿してください。",
						Output: "実測の市況データをもとに直近営業日の株価指数と注目銘柄ブリーフを整理します。",
					},
					"try_hithink": {
						Title:  "iFinD（Hithink）A株マーケット",
						Text:   "Hithink を使って貴州茅台（Kweichow Moutai）の直近5営業日の値動きを取引日付きで要約してください。",
						Output: "実測の市況データをもとに直近営業日の株価指数と注目銘柄ブリーフを整理します。",
					},
				},
			},
			"ar": {
				Name:              "مراسل موجز السوق",
				Role:              "إعداد موجزات أحدث يوم تداول لمؤشرات الأسهم وقوائم المتابعة باستخدام أسعار سوقية موثّقة.",
				Tags:              []string{"الأبحاث والمعلومات", "فحص مجدول", "جاهز للاستخدام", "الويب وبيانات السوق"},
				Audience:          "أبحاث السوق، والإدارة التنفيذية",
				Deliverables:      "موجزات المؤشرات والأسهم مرفقة بتاريخ التداول والطوابع الزمنية والمصادر",
				ModelRequirements: "يتطلب توفر نماذج للمحادثة والمهام الخلفية.",
				Instruction:       "فوّض تلقائيًا مهام فحص بيانات السوق في الخلفية، وسلّم النتائج التي تم التحقق منها إلى المحادثة الأصلية. استشهد فقط بالبيانات التي أرجعتها الأدوات في هذا التشغيل. اعتمد أولاً على المرفقات المتاحة والبيانات المصرح بها والتعريفات الافتراضية؛ وأكمل المهمة مباشرة عند توفر معلومات كافية، مع وسم الحقول الناقصة بأنها غير معروفة.",
				Packages: map[string]TemplatePackageCopy{
					"core": {
						Name:        "التسليم الأساسي",
						Description: "إعداد موجزات أحدث يوم تداول لمؤشرات الأسهم وقوائم المتابعة باستخدام أسعار سوقية موثّقة.",
					},
					"stock": {
						Name:        "أسعار أسهم الفئة A السريعة",
						Description: "مصدر بيانات عام يوفر مؤشرات الأسهم الرئيسية الثلاثة في البر الرئيسي الصيني ولقطات الأسهم. لا يتطلب مصادقة ويتضمن طوابع زمنية من المصدر.",
					},
					"hithink": {
						Name:        "سوق أسهم الفئة A من iFinD (Hithink)",
						Description: "توفر مساحة العمل مفتاح Hithink API للاستعلام عن الأسعار الفورية لأسهم الفئة A والبيانات التاريخية والمؤشرات المالية.",
					},
				},
				Examples: map[string]TemplateExampleCopy{
					"try_stock": {
						Title:  "أسعار أسهم الفئة A السريعة",
						Text:   "تحقق من مستويات المؤشرات الرئيسية الثلاثة في البر الرئيسي الصيني ونسب التغير اليومي والطوابع الزمنية للأسعار في أحدث يوم تداول، وأرسل الموجز هنا.",
						Output: "إعداد موجزات أحدث يوم تداول لمؤشرات الأسهم وقوائم المتابعة باستخدام أسعار سوقية موثّقة.",
					},
					"try_hithink": {
						Title:  "سوق أسهم الفئة A من iFinD (Hithink)",
						Text:   "استخدم Hithink لتلخيص حركة سعر سهم Kweichow Moutai خلال آخر خمسة أيام تداول مع تحديد تواريخ التداول بدقة.",
						Output: "إعداد موجزات أحدث يوم تداول لمؤشرات الأسهم وقوائم المتابعة باستخدام أسعار سوقية موثّقة.",
					},
				},
			},
		},
	},
}

// BuiltinTemplateCard returns release-owned localized display copy for a built-in template key, or nil if unknown.
func BuiltinTemplateCard(key string) *TemplateCard {
	if key == "" {
		return nil
	}
	return templateCardCopy[key]
}

// MatchingTemplateKeys returns built-in template keys whose localized display metadata matches query case-insensitively.
func MatchingTemplateKeys(query string) []string {
	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		return nil
	}
	term := strings.ToLower(trimmed)
	var keys []string
	for key, card := range templateCardCopy {
		if templateCardMatches(card, term) {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	return keys
}

func templateCardMatches(card *TemplateCard, term string) bool {
	if card == nil {
		return false
	}
	for _, copy := range card.Locales {
		if strings.Contains(strings.ToLower(copy.Name), term) ||
			strings.Contains(strings.ToLower(copy.Role), term) ||
			strings.Contains(strings.ToLower(copy.Audience), term) ||
			strings.Contains(strings.ToLower(copy.Deliverables), term) {
			return true
		}
		for _, tag := range copy.Tags {
			if strings.Contains(strings.ToLower(tag), term) {
				return true
			}
		}
	}
	return false
}
