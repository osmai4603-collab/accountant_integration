# `ARD-P6-02` — محرك القواعد المالية

- **المهمة:** `P6-02`
- **المرحلة:** `P6`
- **تاريخ التقرير:** 2026-12-03
- **الحالة:** منفذة ضمن حدود عقد P5 الحالي
- **الفرع:** `main`
- **Commit:** لا يوجد؛ لم يُطلب إنشاء commit.

## التنفيذ

- أُنشئت حزمة `internal/rules` بواجهة `Evaluator` ونتائج صريحة `ELIGIBLE` و`DEFERRED` و`NOT_APPLICABLE`.
- يختار `RulesStore` القاعدة السارية حسب الوقت وأولوية النطاق `COMPANY > TENANT > GLOBAL`، ثم يثبت `RuleID/RuleVersion` وحزمة الإصدارات الخمسة.
- غياب القاعدة أو وجود نافذة ملتبسة أو إصدار حزمة لا يطابق الحدث يفشل مغلقاً.
- يدعم القياس `TRANSACTION_AMOUNT` فقط حالياً؛ أي `MeasurementBasis` آخر يفشل صراحةً بدلاً من تمرير مبلغ غير محسوب.
- لا تحتوي ملفات الإنتاج في `internal/rules` على معرفات حسابات أو `JournalDraft`.
- `NOT_APPLICABLE` ينتج دليلاً صحيحاً لعدم الأثر على الأب. قيد تعدد قرارات عدم الانطباق في الحدث الواحد موثق في `ARD-P6-04` و`CHG-U04`.

## أدلة القبول

- `GOCACHE=/tmp/codex-go-cache go test ./internal/rules` — ناجح.
- الاختبارات تغطي القبول، التأجيل، عدم الانطباق، القاعدة الغائبة، القواعد الملتبسة، اختلاف `KnowledgeReleaseID`، والقياس غير المدعوم.
- اجتازت اختبارات `rules_store_integration_test.go` على PostgreSQL حي في قاعدة `accounting_test`، بما في ذلك البحث المؤرخ حسب النطاق وحفظ القرار وإعادة تشغيله دون تعديل التاريخ.
- فحص `rg` على ملفات الإنتاج في `internal/rules` لم يجد `AccountID` أو `JournalDraft` أو مراجع حسابات.

## الملفات

- `internal/rules/*`
- `internal/persistence/postgres/orchestration/rules_store.go`
- `internal/persistence/postgres/rules_store_integration_test.go`
