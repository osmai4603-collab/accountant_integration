# المرحلة `P3` — سلامة الأنواع وتفكيك حزمة التخزين وبوابة الاعتماد الشاملة

> [!NOTE]
> **وثيقة مؤرشفة:** الخطة منفذة ومغلقة. لا تُستخدم كمصدر للحالة الحالية؛ راجع [حالة المشروع المعتمدة](../../../CURRENT_PROJECT_STATUS.md) وسجلات الإغلاق [ARD-PA3-01](../../ard/ARD-PA3-01.md) و[ARD-PA3-02](../../ard/ARD-PA3-02.md) و[ARD-P3-03](../../ard/ARD-P3-03.md).

- **الخطة الرئيسية:** [post_audit_remediation_impl_plan.md](post_audit_remediation_impl_plan.md)
- **المرجع المعماري:** `ARCH-007` و`ARCH-004` في [ARCHITECTURE_AUDIT_REPORT_2026-12-07.md](../analysis_reports/ARCHITECTURE_AUDIT_REPORT_AR.md)

---

## `P3-01` — استبدال `interface{}` في `prepareClaimed` بمنفذ `CanonicalEventStore` صريح (`ARCH-007`)

1. **المشكلة التي تحلها:** تقبل دالة `prepareClaimed` في [internal/orchestration/prepare.go](../../../internal/orchestration/prepare.go) معامل `canonicalStore interface{}` وتجري `canonicalStore.(CanonicalEventStore)` وقت التشغيل، مما يخفي الاعتمادية عن توقيع الدالة ويسمح بتخطي حفظ الحدث القياسي بصمت.
2. **الهدف الذي تحققه:** استبدال `interface{}` بواجهة `CanonicalEventStore` الصريحة لتحقيق أمان الأنواع وقت الترجمة (`compile-time type safety`).
3. **نطاق المهمة:**
   - *يشمل:* `internal/orchestration/prepare.go`، ومواضع استدعائها في `processor.go` / `ufis_processor.go` (إن تغيرت)، و`internal/orchestration/processor_test.go`.
   - *لا يشمل:* تعديل `internal/persistence/postgres/*` أو واجهات خارج `internal/orchestration`.
4. **خطوات التنفيذ:**
   1. تغيير معامل `canonicalStore interface{}` في `prepareClaimed` إلى `canonicalStore CanonicalEventStore`، مع تمريره صراحةً (أو اشتقاقه عند الإنشاء في `NewProcessor` / `NewUFISProcessor` أو عبر `if store, ok := p.store.(CanonicalEventStore)` مرة واحدة عند التركيب وليس داخل دالة مساعدة غير منمطة).
   2. تحديث الاختبارات في `internal/orchestration/` للتحقق من حفظ الحدث القياسي ومن حالة `nil` الصريحة عند التعطيل في اختبارات الوحدة.
5. **الاعتماديات:** `P2` (اكتمال جميع مهامها واعتماد المرحلة).
6. **معايير القبول:**
   - [ ] لا تحتوي `internal/orchestration/prepare.go` على أي `interface{}` أو `any` لتمرير المخزن.
   - [ ] تنجح اختبارات `go test -race -count=1 ./internal/orchestration`.

- **ملاحظة التوازي:** تتوازى مع `P3-02` ضمن المجموعة `C`؛ يُمنع تعديل `internal/persistence/postgres/*` أو `cmd/*`.

---

### `P3-02` — تفكيك حزمة `internal/persistence/postgres` إلى حزم فرعية متماسكة (`ARCH-004`)

1. **المشكلة التي تحلها:** تضم حزمة `internal/persistence/postgres` حالياً `25` ملف Go إنتاجياً (`7,733` سطراً) وتستورد `14` حزمة داخلية (`Ce=14, I=0.74`)، مما يجمع محولات التخزين لجميع السياقات (الاستيعاب، UFIS، الإدارة، المطابقة، الموصلات، والمقاييس) في وحدة بناء واختبار واحدة.
2. **الهدف الذي تحققه:** تقسيم `internal/persistence/postgres` تدريجياً إلى حزم فرعية متخصصة حسب المجال (مثل `postgres/schema`, `postgres/ingestion`, `postgres/orchestration`, `postgres/ufis`, `postgres/admin`, `postgres/reliability`, `postgres/connectors`) لخفض `Ce` لكل حزمة تخزين دون تغيير أي منطق SQL أو كسر الاختبارات.
3. **نطاق المهمة:**
   - *يشمل:* `internal/persistence/postgres/*` ونقاط التركيب المستوردة لها (`cmd/api/main.go`, `cmd/worker/bootstrap.go`, `cmd/worker/main.go`, `cmd/worker/pull_job_builder.go`, `cmd/admin/main.go`, `cmd/migrate/main.go`, `tests/testsupport/*`, `internal/persistence/postgres/*_test.go`).
   - *لا يشمل:* تعديل ملفات `migrations/*.sql` أو منطق `internal/orchestration` أو `internal/admin`.
4. **خطوات التنفيذ:**
   1. حصر جميع الدوال والمخازن داخل `internal/persistence/postgres` وتحديد الحزم الفرعية المستهدفة (مع إبقاء حزمة مشتركة صغيرة للمهاجر وفحص المخطط و`EnvSecretRefResolver`).
   2. نقل الملفات واختباراتها إلى الحزم الفرعية تباعاً مع تحديث أسماء الحزم والاستيرادات في `cmd/*` و`tests/testsupport/*`.
   3. التحقق عبر `go list -json ./...` من عدم ظهور أي دورة اعتمادية ومن انخفاض `Ce` لكل حزمة تخزين فرعية.
5. **الاعتماديات:** `P2` (اكتمال جميع مهامها واعتماد المرحلة).
6. **معايير القبول:**
   - [ ] تنقسم `internal/persistence/postgres` إلى حزم فرعية متماسكة مع `0` دورات اعتمادية (`0 SCCs`).
   - [ ] ينخفض `Ce` الأقصى لأي حزمة تخزين فرعية عن القيمة السابقة (`14`).
   - [ ] ينجح `go build ./...` و`go vet ./...` وجميع اختبارات الحزم الفرعية.

- **ملاحظة التوازي:** تتوازى مع `P3-01` ضمن المجموعة `C`؛ تملك حصرياً `internal/persistence/postgres/*` وتحديث استيراداتها في `cmd/*` و`tests/testsupport/*`.

---

### `P3-03` — بوابة التحقق الشاملة واعتماد المعالجة المعمارية

1. **المشكلة التي تحلها:** التأكد من تكامل جميع تعديلات المراحل `P1`–`P3` معاً دون انحدار وظيفي أو معماري قبل إغلاق الخطة.
2. **الهدف الذي تحققه:** تنفيذ بوابة التحقق الكاملة وإصدار الأدلة النهائية وتحديث القياسات المعمارية مقارنةً بخط الأساس `85907dd`.
3. **نطاق المهمة:**
   - *يشمل:* تشغيل فحوص الجودة والبناء والاختبار الشاملة، وإعادة قياس `go list -json ./...`، وتوثيق النتائج في `ARD-P3-03.md`.
   - *لا يشمل:* تعديل كود المشروع.
4. **خطوات التنفيذ:**
   1. التحقق من تنسيق Go (`gofmt -l cmd internal tests`) وفحص الوثائق (`python3 scripts/check_docs_links.py`).
   2. تشغيل `go vet ./...` و`go build ./...`.
   3. تشغيل `go test -race -count=1 ./...` (ومعه اختبارات PostgreSQL 16 الحية إذا توفرت `INTEGRATION_DB_DSN` و`ENGINE_DB_DSN`؛ وإلا توثيق سبب التخطي بوضوح).
   4. إعادة قياس `go list -json ./...` ومقارنة `Ce` و`SCCs` واختبارات الحدود مع خط الأساس الأولي في الخطة.
5. **الاعتماديات:** `P3-01`، `P3-02`.
6. **معايير القبول:**
   - [ ] اجتياز `gofmt`, `go vet ./...`, `go build ./...`, و`go test -race -count=1 ./...` بنسبة نجاح 100%.
   - [ ] اجتياز `TestArchitectureImportBoundaries` في `tests/contract`.
   - [ ] توثيق جميع النتائج والأدلة الفعلية في `docs/ard/ARD-P3-03.md` دون أي ادعاء غير متحقق.
