# `ARD-P5-04` — هجرات قاعدة البيانات لمستودعات UFIS والأحداث المشتقة

- **المهمة:** `P5-04`
- **المرحلة:** `P5`
- **تاريخ الإتمام:** 2026-12-03
- **الحالة عند الإغلاق:** منفذة
- **Commit:** غير متاح؛ لم يُنشأ commit ضمن طلب التنفيذ.
- **الفرع/بيئة التنفيذ:** `main`، PostgreSQL 18.6 محلياً (Go `1.26.3`).
- **الاعتماد:** `P5-02`، `P5-03`، و`ADQ-02/ADQ-03/ADQ-07`.

## 1. ملخص التنفيذ وحدود المهمة

- **الالتزام بنطاق المهمة:** أُضيفت هجرة `000004_ufis_foundations_and_dictionaries` صعوداً وهبوطاً، وتشمل حزم الإصدارات، ومرآة كتالوج الأحداث، والقواعد المؤرخة، وخرائط التوجيه، وقرارات الاشتقاق، والأحداث المالية المشتقة، وتحديث حارس حالات `inbox_events`.
- **حدود المهمة:** لم تُعدَّل بيانات `P1`–`P4` القائمة، ولم يُعدَّل كود `internal/contracts` ضمن هذه المهمة.
- **التنسيق:** طابقت الهجرة أسماء الحالات والانتقالات المعتمدة في `P5-03`.

## 2. الجداول والقيود

| الجدول | الغرض | قيود أساسية |
| :--- | :--- | :--- |
| `ufis_knowledge_releases` | تثبيت الإصدارات الخمسة مع النطاق والنافذة | شكل النطاق، نافذة صحيحة، فرادة `release_code` ونسخة الإصدارات لكل نطاق |
| `ufis_financial_events_catalog` | مرآة كتالوج الأحداث المالية | شكل النطاق، نافذة صحيحة، فرادة `(code, version)` لكل نطاق |
| `ufis_financial_rules` | شروط الأهلية والاعتراف والقياس | منع معرّفات الحسابات، `Outcome` محدود، فرادة `(rule_id, version)` |
| `ufis_accounting_mappings` | الحسابات والأبعاد وقوالب القيود | `functional_currency` بصيغة `ISO 4217`، منع شروط الاعتراف، فرادة `(mapping_id, version)` |
| `derivation_decisions` | قرارات `0/1/N` ودليلها | `outcome` و`derived_count` متطابقان، منع الأدلة الفارغة، فرادة `(parent_event_id, sub_idempotency_key)` |
| `derived_financial_events` | الأحداث المالية المشتقة | فرادة `(tenant_id, company_id, parent_event_id, sub_idempotency_key)`، ربط القرار بالأب والمفتاح، منع العكس الذاتي |

### 2.1 الحماية الدلالية

- `derived_financial_events` يفرض مفتاحاً دلالياً فريداً؛ إعادة التشغيل لا تُنشئ مشتقاً مكرراً.
- القرار المرتبط يجب أن يطابق `(parent_event_id, sub_idempotency_key)` عبر مفتاح أجنبي مركّب.
- حذف قرار أو حزمة إصدار مرتبطة بحدث قائم مقيّد (`ON DELETE RESTRICT`).
- trigger `inbox_events_no_financial_impact_evidence` يمنع `NO_FINANCIAL_IMPACT` قبل وجود قرار مطابق.
- trigger `ufis_reject_effective_overlap` يمنع تداخل النوافذ النشطة داخل النطاق نفسه، باستخدام قفل استشاري معاملاتي بدلاً من `btree_gist`.

### 2.2 حارس الحالات

تم تحديث:

- `inbox_events_status_check` لإضافة `NO_FINANCIAL_IMPACT` و`PARTIALLY_POSTED`.
- `guard_inbox_event_status_transition()` لمطابقة `internal/contracts/lifecycle_fsm.go` بالكامل.

## 3. أدلة القبول

| المعيار | الدليل | النتيجة |
| :--- | :--- | :--- |
| تطبيق `up` → `down` → `up` | `TestP5MigrationRollsBackAndReappliesCleanly` وتشغيل `psql` يدوي على PostgreSQL 18.6 | ناجح |
| تطابق `CHECK` والحارس مع `FSM` | `TestP5NoFinancialImpactRequiresDecisionEvidence` + مراجعة SQL مقابل `lifecycle_fsm.go` | مطابق |
| إلزام قرار لكل `NO_FINANCIAL_IMPACT` | `TestP5NoFinancialImpactRequiresDecisionEvidence` | مرفوض بلا قرار، مقبول معه |
| فرادة المفتاح الدلالي ومنع التكرار | `TestP5SemanticIdentityUniquenessAndOrdering` | التكرار مرفوض حتى مع `DerivedSeq` مختلف |
| تثبيت `knowledge_release_id` وربطه بالإصدارات | القيد `NOT NULL` + المفتاح الأجنبي + أعمدة الإصدارات في `derived_financial_events` | متحقق |
| منع تداخل النوافذ المؤرخة | `TestP5DecisionShapeAndEffectiveWindowConstraints` | التداخل مرفوض، والتجاور مقبول |
| منع أدلة قرار ناقصة | `TestP5DecisionShapeAndEffectiveWindowConstraints` | `derived_count` و`rule_id` غير الصالحين مرفوضان |
| سلامة المخطط بعد إعادة التطبيق | `CheckIntegrationSchema` أُضيف للتحقق من الجداول الستة الجديدة | ناجح |

**نتيجة التشغيل الفعلي:**

```text
ok github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres 1.256s
--- PASS: TestP5MigrationRollsBackAndReappliesCleanly
--- PASS: TestP5NoFinancialImpactRequiresDecisionEvidence
--- PASS: TestP5SemanticIdentityUniquenessAndOrdering
--- PASS: TestP5DecisionShapeAndEffectiveWindowConstraints
```

## 4. الملفات

- `migrations/000004_ufis_foundations_and_dictionaries.up.sql` (جديد).
- `migrations/000004_ufis_foundations_and_dictionaries.down.sql` (جديد).
- `internal/persistence/postgres/ufis_schema_test.go` (جديد).
- `internal/persistence/postgres/health.go` (التحقق من الجداول الجديدة).
- `internal/persistence/postgres/p2_postgres_integration_test.go` و`cmd/api/p2_e2e_integration_test.go` (إضافة `000004` إلى قائمة الهجرات).
- `internal/persistence/postgres/p4_migration_test.go` (إنزال `000004` قبل اختبار P4 ثم إعادة تطبيقه).

## 5. ملاحظات ومخاطر

- الهجرة لا تتطلب أي extension؛ هذا يقلل مخاطر الصلاحيات والبيئات المعزولة.
- منع التداخل الزمني يعتمد على trigger وقفل استشاري؛ وهو كافٍ للكتابة عبر `cmd/admin` في `P7`، ويجب إبقاؤه عند أي كتابة موازية مستقبلية.
- `ufis_financial_events_catalog` مرآة تسجيلية؛ مصدر الحقيقة الدلالي يبقى العقود المؤرخة وفق `ADQ-03 (أ)`.
- لا تُدرج الهجرة أي بيانات أعمال أو أسرار.
