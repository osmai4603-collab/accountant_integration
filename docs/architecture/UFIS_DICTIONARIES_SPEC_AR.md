# مواصفة المستودعات المعرفية الأربعة (`UFIS Dictionaries Specification`)

- **الحالة:** معتمد
- **المالك:** Architecture/Domain Owner
- **آخر مراجعة:** 2026-12-05
- **المصدر المعتمد (Canonical Source):** ./UFIS_DICTIONARIES_SPEC_AR.md
- **النطاق:** قواميس UFIS والعقود المرجعية المرتبطة بها.

- **المهمة المرتبطة:** `P5-02`
- **المرحلة:** `P5`
- **التاريخ:** 2026-12-03
- **الحالة:** معتمدة وملزمة للنظام (`P5` وما بعدها)
- **المرجع المرجعي:** [UFIS_STANDARDS_COMPLEMENT_AR.md](../analysis/UFIS_STANDARDS_COMPLEMENT_AR.md)
- **الخطة:** [ufis_impl_plan.md](../archive/plans/ufis_impl_plan.md)

> هذه الوثيقة هي **المصدر المعياري الوحيد** لحدود المستودعات الأربعة، ونموذج إصداراتها، والهوية الدلالية، وسياسة `ADQ-07`. أي تعارض بينها وبين كود أو هجرة لاحقة يُعد عيباً يجب تصحيحه لصالح هذه المواصفة أو تحديثها بقرار موثق.

---

## 1. المبادئ الحاكمة

1. **فصل المسؤوليات:** كل مستودع يعرّف نوعاً واحداً من المعرفة، ولا يعيد تعريف معرفة مستودع آخر.
2. **الإصدار قبل التعديل:** لا تعديل موضعي على تعريف مستخدم؛ يُنشأ إصدار جديد مؤرخ.
3. **التثبيت التاريخي:** كل حدث مالي مشتق يحمل `KnowledgeReleaseID` يثبّت خمسة إصدارات معاً.
4. **الهوية الدلالية:** `SubIdempotencyKey` مشتق من دلالة الحدث، وليس من ترتيب العرض.
5. **الفشل المغلق:** التصادم أو غياب الدليل يفشل العملية، ولا يُصلَح بقيمة صامتة.
6. **لا إعادة كتابة للتاريخ:** الإصدار الجديد لا يغيّر نتائج الأحداث السابقة.

---

## 2. دورة الحدث العامة

```text
OperationalEvent (inbox_events)
        │
        ▼
Financial Rules  ──►  DerivationDecision (0 / 1 / N)
        │                     │
        │                     ├── NO_FINANCIAL_IMPACT (0)
        │                     └── SINGLE / MULTIPLE (1 / N)
        ▼
DerivedFinancialEvent(s) (derived_financial_events)
        │
        ▼
Accounting Mapping  ──►  JournalDraft (0..N)  ──►  accountant_engine
        │
        ▼
Parent lifecycle: POSTED / PARTIALLY_POSTED / RECONCILIATION_REQUIRED / NO_FINANCIAL_IMPACT
```

- `inbox_events` يمثل الحدث التشغيلي الأصلي دائماً.
- `derivation_decisions` يمثل قرار `0/1/N` ودليله.
- `derived_financial_events` يمثل الأحداث المالية المشتقة.
- `JournalDraft` يبقى عقد الإرسال الوحيد نحو المحرك (`ADQ-06 (أ)`).

---

## 3. مستودع الأحداث المالية (`Events Dictionary`)

### 3.1 المسؤولية

يعرّف **ماذا يعني** الحدث المالي، وليس متى يُعترف به، ولا إلى أي حساب يُوجَّه.

### 3.2 الحقول المعيارية

| الحقل | الوصف | إلزامي |
| :--- | :--- | :---: |
| `FinancialEventCode` | معرّف دلالي ثابت بصيغة `UPPER_SNAKE_CASE` | نعم |
| `Version` | إصدار تعريف الحدث | نعم |
| `NameAr` / `NameEn` | تسمية بشرية | نعم |
| `Description` | المعنى المالي الدقيق | نعم |
| `Classification` | تصنيف (إيراد، مصروف، ضريبة، تكلفة، تسوية…) | نعم |
| `AllowedCardinality` | `0`, `1`, `N`, `0..1`, `0..N`, `1..N` | نعم |
| `ISO20022Reference` | مرجع تسمية اختياري | لا |
| `XBRLReference` | مرجع عنصر/تصنيف اختياري | لا |

### 3.3 ما يجوز وما لا يجوز

- **يجوز:** تعريف معنى الحدث، تصنيفه، cardinality المسموح، مراجع المعايير.
- **لا يجوز:** شروط أهلية، حسابات، أبعاد محاسبية، أسعار صرف، قوالب قيود.

### 3.4 مكان العيش

- **المصدر الرسمي:** عقود `Go` و/أو `JSON Schema` مؤرخة داخل المستودع البرمجي.
- **المرآة القابلة للاستعلام:** جدول `ufis_financial_events_catalog` في PostgreSQL.
- الجدول مرآة تسجيلية، وليس مصدر الحقيقة الدلالي؛ أي اختلاف يُحسم لصالح العقد المؤرخ.

---

## 4. مستودع البيانات المالية (`Data Dictionary`)

### 4.1 المسؤولية

يعرّف **شكل البيانات ودقتها** (المبالغ، العملات، التواريخ، المراجع)، وليس معناها المالي ولا قواعد الاعتراف.

### 4.2 مكان العيش (`ADQ-03 (أ)`)

- **لا يوجد جدول قاعدة بيانات مستقل** لـ `Data Dictionary`.
- يعيش كعقود `Go` و/أو `JSON Schema` مؤرخة داخل المستودع البرمجي.
- إصداره (`DataDictionaryVersion`) يُسجَّل في `ufis_knowledge_releases` ويُربط بسجلات `Rules/Mapping`.

### 4.3 قواعد إلزامية

| العنصر | القاعدة |
| :--- | :--- |
| المبلغ | `contracts.Money` بدقة عشرية صريحة؛ لا `float` |
| العملة | `ISO 4217` من جدول `Minor Unit Exponent` |
| التاريخ | `TIMESTAMPTZ` بتوقيت `UTC` عند التخزين |
| المراجع | نصية غير فارغة عند الإلزام، ولا تُستخدم كمعرّفات حساب |
| التحقق | مُنشئ `NewMoney` + `ValidatePrecision` + تحقق العقد قبل الإدراج |

### 4.4 الربط بقاعدة البيانات

- الأعمدة الفعلية في `derived_financial_events`: `currency TEXT` بصيغة `^[A-Z]{3}$`، و`amount NUMERIC(38,12)`.
- نسخة البيانات المطبقة تُخزَّن في `data_dictionary_version` على القرار والحدث المشتق.
- لا يُسمح بتغيير معنى عمود قائم دون إصدار جديد وترحيل موثق.

---

## 5. مستودع القواعد المالية (`Financial Rules Dictionary`)

### 5.1 المسؤولية

يقرر **الأهلية والاعتراف والقياس والتأجيل وعدم الأثر**، ويصدر `ReasonCode` حتمياً.

### 5.2 الحقول المعيارية (جدول `ufis_financial_rules`)

| الحقل | الوصف |
| :--- | :--- |
| `RuleID` + `Version` | هوية القاعدة وإصدارها |
| `EventCode` | الحدث التشغيلي/المالي الذي تُطبَّق عليه |
| `EligibilityPredicate` | شرط حتمي بصيغة `JSONB` قابلة للاختبار |
| `RecognitionBasis` / `MeasurementBasis` | أساس الاعتراف والقياس وفق `IFRS` |
| `ReasonCode` | رمز سبب القرار |
| `Outcome` | `NO_FINANCIAL_IMPACT` / `SINGLE_DERIVATION` / `MULTIPLE_DERIVATIONS` |
| `ReversalPolicy` | `COMPENSATE` / `REVERSE` / `NONE` |
| النطاق والنافذة | `scope_type` + `tenant_id` + `company_id` + `effective_from/to` |
| `KnowledgeReleaseID` | ربط اختياري بحزمة الإصدار |

### 5.3 ما يجوز وما لا يجوز

- **يجوز:** شروط الأهلية، أساس الاعتراف والقياس، التأجيل، قرار عدم الأثر، سياسة العكس.
- **لا يجوز:** أي معرّف حساب محاسبي (`account_id`, `gl_account`, `ledger_account`) أو أبعاد أو قالب قيد.

### 5.4 الحماية في قاعدة البيانات

قيد `ufis_financial_rules_no_account_refs` يرفض أي `eligibility_predicate` يحتوي على معرّفات حسابات.

---

## 6. مستودع التوجيه المحاسبي (`Accounting Mapping Dictionary`)

### 6.1 المسؤولية

يحدد **كيف يُترجم الحدث المالي إلى قيد/قيود** (حسابات، أبعاد، عملة، سعر صرف)، وليس ما إذا كان الحدث مؤهلاً.

### 6.2 الحقول المعيارية (جدول `ufis_accounting_mappings`)

| الحقل | الوصف |
| :--- | :--- |
| `MappingID` + `Version` | هوية الخريطة وإصدارها |
| `FinancialEventCode` | الحدث المالي الهدف |
| `JournalTemplate` | قالب القيد (حسابات، أبعاد، اتجاه) |
| `FunctionalCurrency` | عملة الشركة الوظيفية |
| `ExchangeRateSource` | مصدر سعر الصرف عند الحاجة |
| النطاق والنافذة | `scope_type` + `tenant_id` + `company_id` + `effective_from/to` |
| `KnowledgeReleaseID` | ربط اختياري بحزمة الإصدار |

### 6.3 العلاقة بالحدث المشتق و`JournalDraft`

| العلاقة | المعنى |
| :--- | :--- |
| `DerivedFinancialEvent → 0 JournalDraft` | الحدث المشتق لا ينتج قيداً (مثلاً حدث معلوماتي أو مؤجل) |
| `DerivedFinancialEvent → 1 JournalDraft` | الحالة الشائعة |
| `DerivedFinancialEvent → N JournalDraft` | قالب متعدد الأسطر/القيود؛ كل `JournalDraft` متوازن ويُرسل ضمن مجموعة الترحيل |

- لا يُفترض `1-to-1` بين الحدث التشغيلي والحدث المالي المشتق، ولا بين الحدث المشتق و`JournalDraft`.
- يبقى `JournalDraft` العقد الوحيد نحو المحرك؛ تعدد القيود يعني تعدد عمليات الإرسال داخل `Posting Set` وليس عقداً جديداً.

### 6.4 ما يجوز وما لا يجوز

- **يجوز:** الحسابات، الأبعاد، العملة، سعر الصرف، قالب القيد.
- **لا يجوز:** شروط أهلية أو اعتراف أو `ReasonCode` أو قرار `0/1/N`.

---

## 7. مصفوفة حدود المستودعات

| العنصر | `Events` | `Data` | `Rules` | `Mapping` | مصدر الحقيقة |
| :--- | :---: | :---: | :---: | :---: | :--- |
| `FinancialEventCode` | ✓ | — | يقرأ | يقرأ | Events |
| معنى الحدث وتصنيفه | ✓ | — | — | — | Events |
| `AllowedCardinality` | ✓ | — | يقرأ | — | Events |
| شكل المبلغ والعملة | — | ✓ | يقرأ | يقرأ | Data / `Money` |
| التحقق من الدقة | — | ✓ | — | — | Data / `Money` |
| شرط الأهلية | — | — | ✓ | — | Rules |
| أساس الاعتراف والقياس | — | — | ✓ | — | Rules |
| `ReasonCode` | — | — | ✓ | — | Rules |
| `Outcome` (`0/1/N`) | — | — | ✓ | — | Rules |
| سياسة العكس | — | — | ✓ | يقرأ | Rules |
| الحسابات | — | — | ✗ | ✓ | Mapping |
| الأبعاد | — | — | ✗ | ✓ | Mapping |
| سعر الصرف | — | — | ✗ | ✓ | Mapping |
| قالب القيد | — | — | ✗ | ✓ | Mapping |
| `KnowledgeReleaseID` | يقرأ | يقرأ | ✓ | ✓ | KnowledgeRelease |

**قاعدة صارمة:** لا يُسمح بتكرار دلالي بين المستودعات. إذا احتاج مستودع قيمة من مستودع آخر، يقرأها بمرجع إصدار، ولا يعيد تعريفها.

---

## 8. نموذج `KnowledgeRelease`

### 8.1 الحزمة الخماسية

كل صف في `ufis_knowledge_releases` يثبّت:

1. `EventDictionaryVersion`
2. `DataDictionaryVersion`
3. `FinancialRulesVersion`
4. `AccountingMappingVersion`
5. `ContractSchemaVersion`

مع `ReleaseCode` فريد داخل النطاق.

### 8.2 نطاق التطبيق والأسبقية

| `scope_type` | الحقول الإلزامية | الأسبقية |
| :--- | :--- | :---: |
| `GLOBAL` | لا `tenant_id` ولا `company_id` | الأدنى |
| `TENANT` | `tenant_id` فقط | متوسطة |
| `COMPANY` | `tenant_id` + `company_id` | الأعلى |

عند اختيار حزمة لحدث ما: تُفضَّل `COMPANY` ثم `TENANT` ثم `GLOBAL`، ضمن نافذة السريان `[effective_from, effective_to)`.

### 8.3 النوافذ المؤرخة

- يُطبَّق `[effective_from, effective_to)`، و`effective_to = NULL` يعني مفتوحة.
- تُرفض النوافذ المتداخلة للسجلات النشطة في النطاق نفسه.
- السجلات غير النشطة (`is_active = false`) تُحفظ تاريخياً ولا تشارك في الاختيار.
- الحماية عبر trigger `ufis_reject_effective_overlap` وقفل استشاري معاملاتي، دون الحاجة إلى `btree_gist`.

### 8.4 إعادة التفسير التاريخي

- الحدث التاريخي يحتفظ بـ`KnowledgeReleaseID` الأصلي.
- لا تُعاد معالجة حدث تاريخي بحزمة جديدة تلقائياً.
- إعادة التفسير تتم فقط عبر:
  1. إعادة معالجة صريحة مسجلة بإصدار جديد، أو
  2. قرار إداري موثق في `cmd/admin` (P7).
- كل إعادة معالجة تُنتج قراراً جديداً وحدثاً مشتقاً جديداً، ولا تُعدّل السجل التاريخي.

---

## 9. الهوية الدلالية `SubIdempotencyKey`

### 9.1 الصيغة

```text
SubIdempotencyKey = SHA-256(
  canonical_json(
    formula_version = "ufis-sub-idempotency-v1",
    parent_idempotency_key,
    financial_event_code,
    source_line_key,
    semantic_target_key,
    business_discriminator
  )
)
```

التنفيذ في `internal/contracts/derived_event.go`:

- `ComputeSubIdempotencyKey(...)`
- `DerivedFinancialEvent.ExpectedSubIdempotencyKey()`
- `ValidateDerivedIdentities(...)`

### 9.2 القواعد

1. `DerivedSeq` **ليس** جزءاً من الصيغة؛ هو ترتيب عرض فقط.
2. تغيير ترتيب الاشتقاق لا يغيّر المفتاح.
3. أي تصادم بين مشتقين من الحدث نفسه يُرجع `ErrDerivationIdentityCollision` ويفشل العملية.
4. لا يُعالج التصادم بإضافة لاحقة أو رقم تسلسلي صامت.
5. قاعدة البيانات تفرض فرادة `(tenant_id, company_id, parent_event_id, sub_idempotency_key)`.

---

## 10. قرارات `0 / 1 / N` و`NO_FINANCIAL_IMPACT`

### 10.1 عقد `DerivationDecision`

| الحقل | الوصف |
| :--- | :--- |
| `ID` | معرف القرار |
| `ParentEventID` / `ParentIdempotencyKey` | الحدث الأب |
| `SubIdempotencyKey` | فارغ لحالة `0` أو قرار أبوي لـ`N` |
| `Outcome` | `NO_FINANCIAL_IMPACT` / `SINGLE_DERIVATION` / `MULTIPLE_DERIVATIONS` |
| `DerivedCount` | `0` أو `1` أو `>= 2` بحسب النتيجة |
| `RuleID` + `RuleVersion` | القاعدة الحاكمة |
| `ReasonCode` | سبب القرار |
| `KnowledgeReleaseID` | الحزمة المثبتة |
| `EventDictionaryVersion` / `DataDictionaryVersion` / `ContractSchemaVersion` | الإصدارات الخمسة |
| `DecidedAt` | وقت القرار |

### 10.2 قواعد التحقق

- `NO_FINANCIAL_IMPACT`: `DerivedCount = 0`، `SubIdempotencyKey = ''`، ولا بد من `RuleID` و`RuleVersion` و`ReasonCode` و`KnowledgeReleaseID`.
- `SINGLE_DERIVATION`: `DerivedCount = 1`، و`SubIdempotencyKey` غير فارغ.
- `MULTIPLE_DERIVATIONS`: `DerivedCount >= 2`؛ يُسمح بقرار أبوي بمفتاح فارغ وقرارات لكل مشتق.
- لا يمكن إدخال الحدث الأب إلى `NO_FINANCIAL_IMPACT` قبل وجود قرار مطابق؛ يفرض ذلك trigger
  `inbox_events_no_financial_impact_evidence`.
- قرار `NO_FINANCIAL_IMPACT` غير المثبت بقاعدة وسبب وإصدار مرفوض في Go وPostgreSQL.

---

## 11. سياسة `ADQ-07` للترحيل الجزئي والذرية

### 11.1 التصنيف

| نوع العملية | السياسة | حالة الأب عند الفشل الجزئي |
| :--- | :--- | :--- |
| مترابطة محاسبياً (قيد واحد أو مجموعة يجب أن تكتمل) | ذرية كاملة | `RECONCILIATION_REQUIRED` / `TERMINAL_FAILED` مع عكس/تعويض |
| مستقلة (مشتقات منفصلة) | ترحيل جزئي مضبوط | `PARTIALLY_POSTED` مع استكمال أو عكس صريح |

### 11.2 مجموعة الترحيل

- `Posting Set` = كل المشتقات المؤهلة للحدث الأب.
- العمليات المترابطة لا تُعتمد إلا إذا رُحّلت كلها.
- المشتقات المستقلة يجوز أن تصل إلى `POSTED` منفردة، ويبقى الأب `PARTIALLY_POSTED` حتى تكتمل أو تُعالج.

### 11.3 العكس والتعويض

- `ReversalOfEventID` يربط الحدث العكسي بالحدث الأصلي.
- لا يعكس الحدث نفسه (`reversal_of_event_id <> derived_event_id`).
- العكس لا يحذف الأصل؛ يُنشئ حدثاً جديداً بحالة `REVERSED` على الأصل عند الاكتمال.
- قرارات الاشتقاق وحزم الإصدار المرتبطة لا تُحذف؛ الحذف مقيّد بـ`ON DELETE RESTRICT`.

### 11.4 حالات الحدث الأب

| الحالة | طرفية | ملاحظات |
| :--- | :---: | :--- |
| `NO_FINANCIAL_IMPACT` | نعم | تتطلب قرار `0` مثبتاً |
| `PARTIALLY_POSTED` | لا | تنتقل إلى `POSTED` أو `RECONCILIATION_REQUIRED` أو فشل |
| `POSTED` | نعم | اكتمال كل المشتقات المؤهلة |
| `RECONCILIATION_REQUIRED` | لا | قابلة للاستكمال أو الفشل |
| `TERMINAL_FAILED` | لا | replay صريح إلى `QUEUED` أو `POSTED` |

### 11.5 حدود المطابقة

- `1-to-0`: حدث تشغيلي بلا مشتقات، مع قرار `NO_FINANCIAL_IMPACT`.
- `1-to-1`: حدث تشغيلي بمشتق واحد.
- `1-to-N`: حدث تشغيلي بعدة مشتقات؛ تُطابق المجموعة كاملة، وتظهر حالات `PARTIALLY_POSTED` بوضوح.
- لا تُعد المجموعة مكتملة إذا بقي أي مشتق مؤهل غير `POSTED` أو `REVERSED`.

---

## 12. مثال فاتورة البيع (`0 / 1 / N`)

### 12.1 الحالة `0` — لا أثر مالي

فاتورة مسودة غير معتمدة أو غير قابلة للاعتراف:

```text
OperationalEvent: commerce.invoice.issued (status=DRAFT)
DerivationDecision:
  Outcome = NO_FINANCIAL_IMPACT
  RuleID = REV-UNRECOGNIZED-001
  RuleVersion = 1
  ReasonCode = INVOICE_NOT_RECOGNIZED
  KnowledgeReleaseID = KR-2026-01
Parent status = NO_FINANCIAL_IMPACT
```

### 12.2 الحالة `1` — حدث مالي واحد

فاتورة بيع بسيطة:

```text
DerivedFinancialEvent:
  FinancialEventCode = SALE_REVENUE
  SourceLineKey = line-1
  SemanticTargetKey = REVENUE
  BusinessDiscriminator = NET
  Amount = 100.00 SAR
  SubIdempotencyKey = SHA-256(...)
```

`Mapping` ينتج `JournalDraft` واحداً متوازناً، ويُرسل إلى المحرك.

### 12.3 الحالة `N` — عدة أحداث مالية

فاتورة بيع مع ضريبة وتكلفة بيع وشحن:

| المشتق | `FinancialEventCode` | `SemanticTargetKey` | `BusinessDiscriminator` |
| :--- | :--- | :--- | :--- |
| 1 | `SALE_REVENUE` | `REVENUE` | `NET` |
| 2 | `SALE_TAX_PAYABLE` | `TAX` | `VAT` |
| 3 | `COST_OF_GOODS_SOLD` | `COGS` | `STOCK` |
| 4 | `SHIPPING_INCOME` | `REVENUE` | `SHIPPING` |

- لكل مشتق `SubIdempotencyKey` مستقل؛ تغيير `DerivedSeq` لا يغيّر الهوية.
- `DerivationDecision` يسجل `MULTIPLE_DERIVATIONS` و`DerivedCount = 4`.
- إذا كانت المشتقات مترابطة محاسبياً، تُرحّل كمجموعة ذرية.
- إذا كانت مستقلة، يُسمح بـ`PARTIALLY_POSTED` مع استكمال أو عكس.

---

## 13. التمثيل في الكود وقاعدة البيانات

### 13.1 العقود (`internal/contracts`)

| الملف | المحتوى |
| :--- | :--- |
| `envelope.go` | `EventStatus` بما فيها `NO_FINANCIAL_IMPACT` و`PARTIALLY_POSTED` |
| `lifecycle_fsm.go` | جدول الانتقالات المطابق لـSQL |
| `derived_event.go` | `DerivedFinancialEvent`, `DerivationDecision`, `DerivedEventStatus`, الهوية الدلالية والأخطاء |
| `money.go` | `Money` ودقة `ISO 4217` |

`internal/contracts` يبقى `Zero-Dependency`: لا `pgx` ولا `sdk.Engine` ولا حزم داخلية.

### 13.2 الهجرة (`migrations/000004_ufis_foundations_and_dictionaries.up.sql`)

| الجدول | الغرض |
| :--- | :--- |
| `ufis_knowledge_releases` | حزمة الإصدارات الخمسة والنطاق والنافذة |
| `ufis_financial_events_catalog` | مرآة كتالوج الأحداث المالية |
| `ufis_financial_rules` | القواعد المؤرخة و`ReasonCode` وسياسة العكس |
| `ufis_accounting_mappings` | التوجيه المحاسبي المؤرخ |
| `derivation_decisions` | قرارات `0/1/N` ودليل `NO_FINANCIAL_IMPACT` |
| `derived_financial_events` | الأحداث المالية المشتقة والهوية الدلالية |

القيود الأساسية:

- فرادة `(tenant_id, company_id, parent_event_id, sub_idempotency_key)`.
- ربط القرار بالحدث المشتق عبر `(parent_event_id, sub_idempotency_key)`.
- منع حذف القرارات والحزم المرتبطة.
- trigger دليل `NO_FINANCIAL_IMPACT`.
- trigger منع تداخل النوافذ النشطة.
- `CHECK` وحارس حالات مطابقان لـ`lifecycle_fsm.go`.

---

## 14. الحوكمة والتغيير

1. تُدار القواعد والخرائط عبر `cmd/admin` في `P7`، لا بتعديل SQL موضعي.
2. كل تغيير ينشئ إصداراً جديداً؛ لا `UPDATE` على تعريف مستخدم.
3. كل قرار إداري يُسجَّل في `audit_records`.
4. كل حدث مشتق يحمل `KnowledgeReleaseID` الأصلي حتى بعد إصدارات لاحقة.
5. أي تغيير في هذه المواصفة يتطلب تحديث سجل تغييرات الخطة `ufis_impl_plan.md`.

---

## 15. خارج النطاق

- تنفيذ محرك الاشتقاق (`P6`).
- بناء واجهات `cmd/admin` (`P7`).
- اختبارات التكامل الحية `0/1/N` (`P8`).
- استيراد `ISO 20022 XSD` أو `XBRL Taxonomy` آلياً.
- تطبيق تفصيلي لمعايير `IFRS 9/15/16` داخل التكامل؛ يبقى التحقق النهائي في المحرك.
