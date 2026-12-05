# تفاصيل المرحلة `P1` — تثبيت النواة الصفرية ومواءمة قاعدة البيانات

> [!NOTE] خطة مكتملة/مؤرشفة
> هذه الوثيقة خطة تنفيذ تاريخية مكتملة. الحالة المعتمدة الحالية في [CURRENT_PROJECT_STATUS.md](../../../CURRENT_PROJECT_STATUS.md) وسجلات الإغلاق في [docs/ard/](../../ard/).

- **المرجع الرئيسي:** [vertical_slice_impl_plan.md](./vertical_slice_impl_plan.md)
- **هدف المرحلة:** تثبيت كائن القيمة `Money` وآلة الحالة المنضبطة `FSM` في `internal/contracts` دون أي تبعيات خارجية، ومواءمة مخطط PostgreSQL (`migrations/`) مع متطلبات الأقفال والتسييج والترتيب وبصمة الحمولة.

---

## `P1-01` — تفعيل كائن القيمة `Money` وقواعد `ISO 4217` في `internal/contracts`

- **المشكلة التي تحلها:** البنية `Money` في [economic_event.go](../../../internal/contracts/economic_event.go) مجرد حاوية بيانات صماء (`struct`) دون مُنشئ يتحقق من رمز العملة (`ISO 4217`) ودون عمليات حسابية تمنع خلط العملات أو فقدان الدقة العشرية.
- **الهدف الذي تحققه:** تحويل `Money` إلى **Value Object** منضبط غير قابل للتعديل في Go يفرض صحة العملة ومقياسها العشري (`Minor Unit Exponent`) ويمنع جمع أو طرح عملتين مختلفتين.
- **نطاق المهمة:**
  - *داخل النطاق:* إنشاء `internal/contracts/money.go` و`internal/contracts/money_test.go` (`NewMoney`, `Add`, `Sub`, `IsZero`, `Equals`, جدول منازل `ISO 4217` الأساسية مثل `0` لـ `JPY`، `2` لـ `SAR/USD/EUR`، `3` لـ `KWD/BHD/OMR/JOD`، وفحص `ValidatePrecision`). ينقل تعريف `Money` من `economic_event.go` إلى `money.go` ويغلق حقليه مع Accessors، مع الحفاظ على شكل JSON (`amount`, `currency`) عبر `MarshalJSON` و`UnmarshalJSON` والتحقق من العملة والدقة عند فك الترميز.
  - *خارج النطاق:* تعديل بقية حقول أو سلوك `EconomicEvent` أو إضافة تبعيات خارجية جديدة (`contracts` لا تستورد حزماً داخلية).
- **خطوات التنفيذ:**
  1. تنفيذ فحص `Preflight` (`git status` و`go test ./internal/contracts/...`).
  2. نقل تعريف `Money` إلى `money.go` وإخفاء حقليه مع Accessors؛ إضافة `NewMoney`, `Add`, `Sub`, `IsZero`, `Equals`, `ValidatePrecision` واسم التوافق `ValidateScale` بالاعتماد على `shopspring/decimal` فقط.
  3. تنفيذ `MarshalJSON` و`UnmarshalJSON` للحفاظ على مفاتيح JSON الحالية والتحقق من صحة الرمز والدقة عند فك الترميز.
  4. كتابة اختبارات وحدة شاملة في `internal/contracts/money_test.go` تغطي العملة غير المدعومة، رفض جمع `SAR` مع `USD`، دقة العملات ذات 0 و2 و3 منازل عشرية، والـ JSON round-trip.
  5. التحقق من عدم استيراد أي حزمة داخلية عبر `go list -f '{{.Imports}}' ./internal/contracts`.
- **الاعتماديات:** لا شيء.
- **معايير القبول:**
  - [x] اجتياز `go test -v ./internal/contracts/...` لجميع حالات `Money` دون تخطي أي حالة.
  - [x] إثبات خلو `internal/contracts` من أي استيراد لحزم `internal/*` الأخرى أو `accountant_engine`.
  - [x] عدم وجود أي استخدام لـ `float32` أو `float64` في `internal/contracts`.
  - [x] حقلا `Money` خاصان، وعمليات JSON تحفظ بنية `amount` و`currency` وترفض قيماً غير صالحة.
- **ملاحظة التوازي:** أمكن تنفيذها بالتوازي مع `P1-02` بعد فصل ملكية الملفات؛ نقلت `P1-01` تعريف `Money` وحده من `economic_event.go` بموافقة موثقة في `CHG-002`، ولم تعدل `envelope.go`.

---

### `P1-02` — تنفيذ آلة الحالة المنضبطة (`Lifecycle FSM`) في `internal/contracts`

- **المشكلة التي تحلها:** حالات `EventStatus` معرفة كثوابت في [envelope.go](../../../internal/contracts/envelope.go)، لكن لا يوجد جدول انتقالات قانوني يمنع القفز من `RECEIVED` إلى `POSTED` أو تعديل حالة نهائية.
- **الهدف الذي تحققه:** توفير آلة حالة محدودة حتمية (`CanTransition`, `ValidateTransition`, `IsTerminal`) تلتزم بها طبقة التنسيق ومخزن الحالة.
- **نطاق المهمة:**
  - *داخل النطاق:* إنشاء `internal/contracts/lifecycle_fsm.go` و`internal/contracts/lifecycle_fsm_test.go` لجميع الحالات الـ 11 المعرفة في `envelope.go`.
  - *خارج النطاق:* منطق `Retry` أو `SKIP LOCKED` أو تخزين PostgreSQL.
- **خطوات التنفيذ:**
  1. مراجعة الثوابت الـ 11 في `envelope.go` وتثبيت خريطة `allowedTransitions` المطابقة للتحليل المرجعي في [03-DOMAIN-RULES-PROCESSING-CORE.md](../../analysis/ddd-components/03-DOMAIN-RULES-PROCESSING-CORE.md)، مع انتقال `RECEIVED -> REJECTED` المحدد في مواصفة دورة الحياة §7.2.
  2. تنفيذ `CanTransition(from, to EventStatus) bool` (مع دعم `Idempotent` عندما `from == to`) و`ValidateTransition(from, to EventStatus) error` و`IsTerminal(s EventStatus) bool`.
  3. كتابة اختبارات جدولية (`Table-Driven Tests`) في `lifecycle_fsm_test.go` تغطي كل الانتقالات القانونية والانتقالات المحظورة (مثل `RECEIVED -> POSTED` أو `POSTED -> QUEUED`).
- **الاعتماديات:** لا شيء.
- **معايير القبول:**
  - [x] اجتياز `go test -v ./internal/contracts/...` لجميع حالات الانتقال القانونية والمرفوضة.
  - [x] تطابق جميع حالات `EventStatus` الـ 11 في `envelope.go` مع خريطة الانتقالات دون حالات يتيمة.
- **ملاحظة التوازي:** متوازية مع `P1-01`؛ يُحظر تعديل `envelope.go` أو `money.go`.

---

### `P1-03` — مراجعة ومواءمة مخطط قاعدة البيانات (`migrations/`) مع متطلبات التزامن وبصمة الحمولة

- **المشكلة التي تحلها:** بمراجعة [000001_init_integration_core.up.sql](../../../migrations/000001_init_integration_core.up.sql)، تبيّن غياب أعمدة حرجة مطلوبة لقواعد العمل: `fencing_token`، `version` (للـ `CAS`)، `ordering_key` (لـ `Sequential Convoy`)، و`payload_digest` (لكشف تعارض مفتاح التكرار)، إضافةً إلى تسمية `lease_until` مقابل `lease_expires_at` وتخزين الحمولة كـ `JSONB` فقط.
- **الهدف الذي تحققه:** مواءمة جدول `inbox_events` والفهارس مع آلة الحالة وقواعد `BR-ING` و`BR-ORCH` بشكل قابل للتطبيق والتراجع (`up`/`down`).
- **نطاق المهمة:**
  - *داخل النطاق:* إنشاء ترحيل جديد `migrations/000002_align_lifecycle_and_idempotency.up.sql` و`.down.sql` يضيف: `payload_digest TEXT NOT NULL` (SHA-256 سداسي عشري)، `raw_payload_bytes BYTEA NOT NULL`، `ordering_key TEXT`، `fencing_token BIGINT NOT NULL DEFAULT 0`، `version BIGINT NOT NULL DEFAULT 1`، وفهارس جزئية لمسار السحب و`ordering_key` و`lease_until`، وقيد أسماء الحالات الـ11، وtrigger يفرض انتقالات `EventStatus` القانونية عند التحديث. يستخدم الترحيل بايتات تمثيل `JSONB` القانوني لحساب بصمة السجلات السابقة لأن بايتات الطلب الأصلية غير محفوظة في المخطط الحالي. يجب أن يرفض `down` التراجع إذا وُجدت بيانات تشغيلية جديدة لا يمكن استعادتها من أعمدة الإصدار السابق.
  - *خارج النطاق:* تغيير جداول `accountant_engine` أو كتابة كود Go في `persistence/postgres`.
- **خطوات التنفيذ:**
  1. مقارنة كل عمود في `000001_init_integration_core.up.sql` بمتطلبات `P2` و`P4`.
  2. كتابة `000002_align_lifecycle_and_idempotency.up.sql` مع backfill آمن باستخدام SHA-256 للبصمة والبايتات، وقيود `CHECK` للحالات الـ11، وtrigger انتقالات مطابق لـ `lifecycle_fsm.go` يسمح بالانتقال الذاتي idempotent ويرفض غير القانوني بـ SQLSTATE `23514`، وفهارس جزئية لـ `status IN ('ACCEPTED', 'QUEUED', 'RETRY_WAIT')` و`ordering_key` و`lease_until`.
  3. كتابة `000002_align_lifecycle_and_idempotency.down.sql` للتراجع الآمن.
  4. التحقق من صحة بناء الجملة SQL وتطبيق الترحيل صعوداً وهبوطاً على بيئة اختبار محلية (أو توثيق سبب التعذر إن لم يتوفر خادم PostgreSQL محلي في الجلسة).
- **الاعتماديات:** `P1-02` (لتأكيد قائمة الحالات النهائية في `EventStatus`).
- **معايير القبول:**
  - [x] وجود ملفي `000002_align_lifecycle_and_idempotency.up.sql` و`.down.sql` متكاملين وقابلين للتراجع.
  - [x] تغطية الأعمدة: `payload_digest`, `fencing_token`, `version`, `ordering_key`, `lease_until` (موثقة بوضوح).
  - [x] فهارس جزئية لـ convoy و`lease_until`، ورفض التراجع الذي يفقد بيانات تشغيلية جديدة.
  - [x] رفض انتقالات FSM غير القانونية في PostgreSQL والسماح بالتكرار idempotent؛ إزالة trigger ودالته عند التراجع.
  - [x] التحقق من تطبيق الترحيل صعوداً وهبوطاً أو توثيق نتيجة الفحص الفعلي.
