# `ARD-P6-01` — محرك اشتقاق الأحداث المالية

- **المهمة:** `P6-01`
- **المرحلة:** `P6`
- **تاريخ التقرير:** 2026-12-03
- **الحالة:** منفذة
- **الفرع:** `main`
- **Commit:** لا يوجد؛ لم يُطلب إنشاء commit.

## التنفيذ

- أُنشئت حزمة `internal/derivation` بواجهة `Deriver` ونتيجة `DerivationResult` التي تحتوي قرار الاشتقاق وقائمة الأحداث.
- تولد الهوية الفرعية من الحقول الدلالية عبر صيغة العقود، وتُرتب المخرجات ترتيباً معيارياً. لا تُستخدم `DerivedSeq` في الهوية.
- يفشل الاشتقاق عند التصادم الدلالي عبر `contracts.ErrDerivationIdentityCollision`.
- عند غياب `DecidedAt` و`ReceivedAt` يفشل الاشتقاق بدلاً من تسجيل وقت حالي غير حتمي.
- يكتب `DerivationStore.Save` القرارات والأحداث في معاملة واحدة، ويقبل إعادة التشغيل المطابقة ويرفض اختلاف الدليل.

## أدلة القبول

- `GOCACHE=/tmp/codex-go-cache go test ./internal/derivation` — ناجح.
- تغطي الاختبارات حالات `0` و`1` و`N`، ترتيب المدخلات، ثبات المفاتيح، والتصادم.
- اختبارات PostgreSQL الحية، ومنها `TestDerivationStorePersistsMultipleAndReplaysIdempotently` لإعادة حفظ `N` مشتقات ومنع تكرارها، اجتازت على قاعدة `accounting_test` بمخططات مؤقتة.

## الملفات

- `internal/derivation/derivation.go`
- `internal/derivation/result.go`
- `internal/derivation/derivation_test.go`
- `internal/persistence/postgres/derivation_store.go`
- `internal/persistence/postgres/derivation_store_integration_test.go`
