# `ARD-P6-03` — توجيه الأحداث المشتقة إلى `JournalDraft`

- **المهمة:** `P6-03`
- **المرحلة:** `P6`
- **تاريخ التقرير:** 2026-12-03
- **الحالة:** منفذة
- **الفرع:** `main`
- **Commit:** لا يوجد؛ لم يُطلب إنشاء commit.

## التنفيذ

- أُضيف `MapDerived` مع إبقاء `Map` القديم متوافقاً لمسار `P2`.
- يرفض مسار المشتقات أي قرار غير `ELIGIBLE`، ولا يعيد تقييم الأهلية أو يغيّر قرار `Rules`.
- يثبت المخرج معرّف الخريطة وإصدارها ومعرّف القاعدة وإصدارها، ويتحقق من تطابق `KnowledgeReleaseID` بين `Rules` و`Mapping`.
- يضيف `MapDerivedMany` لدعم صفر أو أمر واحد أو مجموعة أوامر؛ قالب `journal_drafts` يستخدم مفاتيح ثابتة ونسب مبلغ موجبة مجموعها `1`، ويتحقق من اتزان كل مسودة.
- إصلاح اختيار الخريطة المؤرخة: تُقدَّم خريطة الشركة على المستأجر ثم العامة، ولا تُعامل الخريطة الأقل أولوية كتصادم.

## أدلة القبول

- `GOCACHE=/tmp/codex-go-cache go test ./internal/mapping` — ناجح، بما فيه اختبارات التوافق القديمة.
- الاختبارات الجديدة تغطي `1-to-0` و`1-to-N` والاتزان ومفاتيح الأوامر وثبات حزمة الإصدار ورفض النسب غير الصالحة.
- اجتاز اختبار PostgreSQL الحي اختيار أولوية خرائط الشركة/المستأجر/العامة على قاعدة `accounting_test` بمخطط مؤقت.

## الملفات

- `internal/mapping/derived.go`
- `internal/mapping/derived_test.go`
- `internal/persistence/postgres/orchestration/mapping_store.go`
- `internal/persistence/postgres/p2_postgres_integration_test.go`
