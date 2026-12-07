# الخطة التنفيذية المنفصلة لمعالجة بقايا `internal/persistence/postgres/orchestration` خارج نطاق `ARCH-002`

> [!NOTE]
> **وثيقة مؤرشفة:** خطة متابعة تاريخية، وليس دليلًا لحالة التنفيذ الحالية. انظر [سجلات ARD](../../ard/) و[حالة المشروع](../../../CURRENT_PROJECT_STATUS.md).

> **نوع الوثيقة:** خطة متابعة / توسعة (Follow-up) خارج نطاق تنفيذ `ARCH-002` المكتمل بالنص الأصلي  
> **المشكلة/الدافع:** بقاء استيراد حزمة `internal/persistence/postgres/orchestration` (أو استخدامها عبر `orchestrationpostgres`) في مسارات تشغيل واختبار غير مغطاة صراحة في `ARCH_002_REMEDIATION_EXECUTION_PLAN_AR.md`، مع ضرورة تجنّب التضارب مع `ARCH-003` (المعالجة الخاصة بـ UFIS في `admin`/`rules`/`mapping`).  
> **المرجعان المعماريان:** [INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md](../../architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md)، [ARCHITECTURE_AUDIT_REPORT_AR.md](./ARCHITECTURE_AUDIT_REPORT_AR.md)  
> **الخطط ذات الصلة:** [ARCH_001_REMEDIATION_EXECUTION_PLAN_AR.md](./ARCH_001_REMEDIATION_EXECUTION_PLAN_AR.md)، [ARCH_002_REMEDIATION_EXECUTION_PLAN_AR.md](./ARCH_002_REMEDIATION_EXECUTION_PLAN_AR.md)، [ARCH_003_REMEDIATION_EXECUTION_PLAN_AR.md](./ARCH_003_REMEDIATION_EXECUTION_PLAN_AR.md)  
> **المراجعة المرجعية للشيفرة:** الالتزام `20d7588` (فرع `main`) وقت إعداد هذا المستند  
> **تاريخ الإعداد:** `2026-12-07`  
> **النطاق:** إزالة/إعادة تموضع **بقايا استخدامات** `internal/persistence/postgres/orchestration` في الملفات المحددة أدناه فقط، **دون** تغيير قواعد/نماذج/تحقق UFIS التي يعالجها `ARCH-003`.

---

## 1. الأسباب الموجبة لهذه الخطة (لماذا منفصلة عن `ARCH-002`)

### 1.1 ما أثبتته مراجعة `ARCH_002_REMEDIATION_EXECUTION_PLAN_AR.md`
عند مراجعة الخطة الأصلية (نصها والأقسام ذات الصلة)، تركّزت بنودها المنفذة/الموصوفة على أمور من قبيل:
- نقل `StatusStore` من `internal/persistence/postgres/admin` إلى `internal/persistence/postgres/ingestion` وتحديث `cmd/api/main.go`.
- نقل `AuditStore` إلى `internal/persistence/postgres/security` ونقل `ReconciliationStore` إلى `internal/persistence/postgres/reconciliation` وتحديث `cmd/admin/main.go` وإزالة استيراد `orchestrationpostgres` من مسارات محددة في تلك الخطة.
- فك اعتماد `persistence/postgres/connectors` عن `internal/admin` عبر عقود في `internal/connectors`.
- إعادة هيكلة `ReplayStore` ونقل قرار الـ Replay إلى `internal/reliability` وقواعد الحدود في `tests/contract/architecture_boundaries_test.go` كما ورد في الخطة.
- تعديلات Phase 3 الموضحة في نص الخطة (نية الآثار الجانبية و`ClaimPolicy` ضمن ما وصفت).

**لم يُذكر صراحة** في خطة `ARCH-002` (كما راُجعت): إزالة/نقل جميع استخدامات `orchestrationpostgres` من:
- `cmd/worker/bootstrap.go`
- `cmd/api/p2_e2e_integration_test.go`

ولا ذُكرت صراحة مهام نقل بقية مخازن حزمة `internal/persistence/postgres/orchestration/*` (مثل Identity/Fx/Derivation/Rules/PostingSet وواجهاتها/مواقعها النهائية) ضمن بنودها المتعمدة.

### 1.2 ما الموجود فعليًا في الشيفرة (حالة البقايا)
وفق فحص الشيفرة الحالي (وقت إعداد هذا المستند):
- `cmd/worker/bootstrap.go` يستورد `orchestrationpostgres` ويستخدمه لإنشاء:
  - `NewIdentityMappingStore`
  - `NewFXRateStore`
  - `NewDerivationPlanStore`
  - `NewDerivationStore`
  - `NewRulesStore`
  - `NewPostingSetStore`
- `cmd/api/p2_e2e_integration_test.go` يستورد `orchestrationpostgres` ويستخدم `NewIdentityMappingStore`.

هذه الاستخدامات **متداخلة** مع مرحلة التشغيل الفعلية (`worker`) واختبار E2E؛ معالجتها دون قرار معماري واضح قد تتعارض مع:
- `ARCH-003` (تركيزها على توحيد تحقق UFIS بين `admin`/`rules`/`mapping` دون مسّ منطق التشغيل/التموضع المذكور هنا إلا ما يتطلبه النقل بحذر)،
- أي توجيهات مستقبلية في `ARCH_001`/`ARCH_002` بشأن ملكية الحزم وحدودها.

### 1.3 سبب الفصل إلى خطة منفصلة
- **تقليل مخاطر التضارب:** تنفيذ “تنظيف شامل” لـ `orchestrationpostgres` الآن قد يغير أسطح استيراد في `cmd/*` واختبارات حساسة بينما يتم العمل أو يُقرأ ضمن سياق `ARCH-003`.
- **وضوح النطاق:** `ARCH-002` وثّقت إنجازات محددة؛ إضافة نطاق جديد إليها بعد وقوع التنفيذ يضعف قابلية التتبع.
- **حاجة لقرار تموضع (Placement):** نقل هذه المخازن إلى حزم نهائية يتطلب مواءمة صريحة مع `INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md` (مثل ملكية `identity`, `mapping`/`rules`/`derivation` ضمن المستوى/الحزمة المناسبة)، وهو قرار معماري قد لا يكون ضمن نص `ARCH-002` الأصلي.

---

## 2. الأهداف واللا أهداف (In / Out of Scope)

### 2.1 الأهداف (In Scope)
- إزالة استخدام `orchestrationpostgres` من:
  - `cmd/worker/bootstrap.go`
  - `cmd/api/p2_e2e_integration_test.go`
- تحديد الوجهة المستهدفة لكل مخزن مُنشأ في هذين الملفين وفق **قرار معماري موثّق** (يُدرج في هذه الخطة قبل التنفيذ أو في موافقة منفصلة)، مع الحفاظ على السلوك الوظيفي.
- تحديث الاستيرادات والمراجع فقط بالقدر اللازم لتحقيق الهدف، مع تشغيل اختبارات/تحقق متفق عليه.

### 2.2 اللا أهداف (Out of Scope — يحظر ضمن هذه الخطة)
- **أي تغيير** في منطق/نماذج/قواعد تحقق UFIS في `internal/admin`, `internal/rules`, `internal/mapping` أو اختبارات `ARCH-003` ذات الصلة، إلا إذا كان تغيير مسار استيراد/تهيئة فقط ولا يغيّر سلوك التحقق (ويجب توثيقه صراحة).
- إعادة فتح أو تعديل بنود `ARCH-003` المعتمدة (التوحيد عبر `rules`/`mapping`، تحديث المواصفة لقسم UFIS، قواعد حدودها).
- توسيع النطاق ليشمل إعادة هيكلة واسعة لحزمة `internal/persistence/postgres/orchestration` بالكامل ما لم يُذكر صراحة في قسم “نطاق التنفيذ المقترح” أدناه ويتمتّع بموافقة منفصلة.

---

## 3. الفرضيات والافتراضات (يجب تأكيدها قبل التنفيذ)
1. تبقى مواصفات `INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md` المصدر المرجعي لاتجاه الاعتمادية والملكية.
2. أي نقل لمخازن من `postgres/orchestration` إلى حزم أخرى يجب أن يحافظ على:
   - قيود التزامن/المعاملات الحالية (خصوصًا المسارات التي تستخدم `*pgxpool.Pool` أو معاملات كما هو الحال في الكود الحالي).
   - نفس عقود الواجهات المستخدمة من `internal/orchestration` وغيرها ما لم يُقرّر تغيير واجهة بشكل منفصل.
3. ملفات `*_integration_test.go` داخل حزمة `internal/persistence/postgres/orchestration` (إن بقيت موجودة) تبقى خارج نطاق هذه الخطة ما لم يُذكر خلاف ذلك صراحة.

---

## 4. قائمة الأثر المعروفة (من فحص الشيفرة الحالي)

| الملف | الاستيراد/الاستخدام | ملاحظة |
|------|----------------------|--------|
| `cmd/worker/bootstrap.go` | `orchestrationpostgres` + `NewIdentityMappingStore`, `NewFXRateStore`, `NewDerivationPlanStore`, `NewDerivationStore`, `NewRulesStore`, `NewPostingSetStore` | مسار تشغيل أساسي؛ أي نقل يتطلب اختبار تكامل/تشغيلي ذي صلة |
| `cmd/api/p2_e2e_integration_test.go` | `orchestrationpostgres` + `NewIdentityMappingStore` | اختبار E2E؛ حساس لبيئة Postgres والـ fixtures |

---

## 5. نطاق التنفيذ المقترح (يُملأ عند الموافقة)

> **ملاحظة:** هذا القسم هو قالب عمل؛ لا يُعد موافقة ضمنيًا على نقل محدد إلا إذا كُتبت الجداول أدناه بوضوح.

### 5.1 مصفوفة نقل مقترحة (مثال يُعدّل)
يجب إكمالها قبل بدء أي تعديل كود:

| المخزن الحالي (`postgres/orchestration`) | الاستخدام في `cmd/worker` / الاختبار | الوجهة المقترحة (حزمة + مسار) | مبرر الملكية (وفق المواصفة) | الحالة |
|------------------------------------------|--------------------------------------|-------------------------------|------------------------------|--------|
| `IdentityMappingStore` | `bootstrap.go`, `p2_e2e_integration_test.go` | _يُحدد_ | _يُحدد_ | قيد القرار |
| `FXRateStore` | `bootstrap.go` | _يُحدد_ | _يُحدد_ | قيد القرار |
| `DerivationPlanStore` | `bootstrap.go` | _يُحدد_ | _يُحدد_ | قيد القرار |
| `DerivationStore` | `bootstrap.go` | _يُحدد_ | _يُحدد_ | قيد القرار |
| `RulesStore` | `bootstrap.go` | _يُحدد_ | _يُحدد_ | قيد القرار |
| `PostingSetStore` | `bootstrap.go` | _يُحدد_ | _يُحدد_ | قيد القرار |

### 5.2 خطوات تنفيذ مقترحة (عالية المستوى)
1. **تجميد القرار المعماري للوجهات** (تعبئة جدول §5.1) مع ربط كل وجهة بـ بند/فقرة في `INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md`.
2. **نقل/إنشاء حزم الوجهة** (إن لزم) مع الحفاظ على واجهات الاستهلاك الحالية قدر الإمكان.
3. **تحديث `cmd/worker/bootstrap.go`**: تغيير الاستيرادات واستدعاءات الإنشاء فقط حسب §5.1.
4. **تحديث `cmd/api/p2_e2e_integration_test.go`**: نفس المبدأ.
5. **تحديث قواعد الحدود** في `tests/contract/architecture_boundaries_test.go` فقط إذا استلزمت الوجهات الجديدة قواعد إضافية/حظرًا (مع توثيق عدم تعارضها مع `ARCH-003`).
6. **إزالة كود/ملفات قديمة** من `postgres/orchestration` فقط بعد التأكد من عدم وجود مراجع أخرى خارج النطاق المتفق عليه (وبموافقة منفصلة إن كان النطاق أوسع).

---

## 6. اعتبارات صارمة لتجنب التضارب مع `ARCH-003`
- لا تعديل على ملفات: `internal/admin/ufis*.go` (منطق/اختبارات UFIS كما في نطاق ARCH-003)، `internal/rules/*` المرتبطة بالتحقق الموحد لـ UFIS، `internal/mapping/*` المرتبطة بقوالب/تحقق UFIS ما لم يكن التغيير **حصريًا** استيرادًا/تهيئة لا تؤثر على السلوك.
- أي PR/دفعة تنفيذية لهذه الخطة يجب أن تذكر صراحة: “لا تغييرات وظيفية في مسار تحقق UFIS ضمن ARCH-003”.
- يفضل تنفيذ هذه الخطة في فرع/دفعة منفصلة عن أي عمل نشط على `ARCH-003`.

---

## 7. قائمة التحقق المقترحة (Verification Checklist) — تُفعّل بعد تحديد الوجهات
- [ ] `go vet ./...`
- [ ] `go build ./...`
- [ ] `go test -race -count=1 ./cmd/worker ./cmd/api` (أو الحزم/الاختبارات المتأثرة بدقة)
- [ ] `go test -race -count=1 ./tests/contract`
- [ ] تشغيل اختبارات E2E/تكامل التي تغطي `p2_e2e_integration_test.go` في البيئة المعتمدة (Postgres/Tilt) مع توثيق النتيجة
- [ ] فحص يدوي سريع: عدم وجود استيراد `orchestrationpostgres` في `cmd/worker/bootstrap.go` و`cmd/api/p2_e2e_integration_test.go` (أو تحديد ما تبقى إن وُجد وبسبب موثق)
- [ ] مراجعة `INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md` إذا تغيّر موضع أي مخزن (تحديث §2.x وجدول §5 عند الحاجة)

---

## 8. ملخص تنفيذي
- **السبب:** بقايا استخدام `orchestrationpostgres` في `cmd/worker/bootstrap.go` و`cmd/api/p2_e2e_integration_test.go` لم تكن مُدرجة كنص تنفيذي صريح في `ARCH_002_REMEDIATION_EXECUTION_PLAN_AR.md`؛ معالجتها الآن داخل سياق ARCH-003 أو كامتداد غير موثق لـ ARCH-002 تخلق تضاربًا في النطاق وتتبع القرارات.
- **القرار:** التعامل مع هذه البقايا كخطة منفصلة (**هذه الوثيقة**) مع قرار تموضع مسبق قبل أي تعديل كود.
- **الضمان:** حظر التعديلات على نطاق تحقق UFIS الخاص بـ `ARCH-003` أثناء تنفيذ هذه الخطة إلا لتغييرات استيراد/تهيئة غير مؤثرة ومُوثّقة.