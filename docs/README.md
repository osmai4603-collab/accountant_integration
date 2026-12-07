# دليل وثائق المشروع (`docs/`)

- **الحالة:** معتمد
- **المالك:** Docs Maintainer
- **آخر مراجعة:** 2026-12-05
- **المصدر المعتمد (Canonical Source):** ./README.md
- **النطاق:** خريطة الوثائق وقواعد المصدر المعتمد والحوكمة.

هذا الدليل يحدد خريطة الوثائق، مصدر الحقيقة، والملكية. أي وثيقة جديدة أو منقولة يجب أن تحافظ على الروابط النسبية وتُحدَّث هنا عند الحاجة.

## خريطة المجلدات

| المجلد | الغرض | الحالة |
| --- | --- | --- |
| [`api/`](./api/) | عقود OpenAPI (`admin`/`inbound`) | نشط (مصدر عقد الواجهة) |
| [`architecture/`](./architecture/) | التصميم المعماري ومواصفات الحدود/UFIS | نشط (مرجعي معماري) |
| [`specifications/`](./specifications/) | الثوابت الوظيفية والتقنية والهندسية | نشط (معياري) |
| [`operations/`](./operations/) | أدلة التشغيل/الإدارة/الترحيل ([`production-runbook-ar.md`](./operations/production-runbook-ar.md)، [`INTEGRATION_PLATFORM_PRODUCTION_READINESS.md`](./operations/INTEGRATION_PLATFORM_PRODUCTION_READINESS.md)، [`integrations/`](./operations/integrations/)) | نشط (تشغيلي) |
| [`references/`](./references/) | مراجع داعمة ومعايير كتابة | نشط/مرجعي |
| [`analysis/`](./analysis/) | تحليلات وبحوث وتقييمات | نشط (تاريخي/تحليلي) |
| [`analysis/evaluation/`](./analysis/evaluation/) | تقارير التقييم | نشط (أحدث تقييم: `PROJECT_EVALUATION_P21_AR.md`) |
| [`analysis/proposals/`](./analysis/proposals/) | مقترحات مستقبلية غير منفذة (لا تُستخدم كمصدر حالة) | مقترح/مرجعي |
| [`plans/`](./plans/) | خطط التنفيذ النشطة فقط؛ لا توجد خطط نشطة حالياً | حاوية نشطة |
| [`references/architectures/`](./references/architectures/) | مراجع معمارية نظرية دائمة | مرجعي |
| [`ard/`](./ard/) | سجلات قرارات/أدلة إغلاق المراحل | نشط (سجل أدلة) |
| [`archive/`](./archive/) | وثائق تاريخية مؤرشفة (لا تُستخدم كمصدر حالة) | مؤرشف |
| [`archive/analysis/`](./archive/analysis/) | تحليلات/تقييمات سابقة مؤرشفة | مؤرشف |
| [`archive/analysis_reports/`](./archive/analysis_reports/) | تقارير التدقيق المعماري وتحليلات/خطط المعالجة المؤرشفة، بما فيها تقرير 2026-12-08 | مؤرشف/تاريخي |
| [`archive/plans/`](./archive/plans/) | خطط التنفيذ المكتملة وملفات مراحلها (`P1`–`P21` وغيرها) | مؤرشف/مكتمل |
| [`archive/plans/architecture_remediation_impl_plan.md`](./archive/plans/architecture_remediation_impl_plan.md) | الخطة المكتملة P1–P3 لمعالجة الفجوات المعمارية والموثوقية | مؤرشف/سياق تاريخي |
| [`archive/plans/P1_critical_containment_and_ufis_resilience.md`](./archive/plans/P1_critical_containment_and_ufis_resilience.md) | تفاصيل المرحلة P1 المكتملة | مؤرشف/سياق تاريخي |
| [`archive/plans/P2_outbox_fencing_and_pipeline_unification.md`](./archive/plans/P2_outbox_fencing_and_pipeline_unification.md) | تفاصيل المرحلة P2 المكتملة | مؤرشف/سياق تاريخي |
| [`archive/plans/P3_config_hardening_and_rate_limit_bounds.md`](./archive/plans/P3_config_hardening_and_rate_limit_bounds.md) | تفاصيل المرحلة P3 المكتملة | مؤرشف/سياق تاريخي |
| [`archive/plans/post_audit_remediation_impl_plan.md`](./archive/plans/post_audit_remediation_impl_plan.md) | خطة PA1–PA3 لمعالجة نتائج التدقيق المعماري اللاحق | مكتملة/مؤرشفة |
| [`archive/plans/sales_only_focus_impl_plan.md`](./archive/plans/sales_only_focus_impl_plan.md) | خطة حصر المنظومة في قطاع المبيعات | مكتملة/مؤرشفة |
| [`archive/plans/architecture_remediation_v2_impl_plan.md`](./archive/plans/architecture_remediation_v2_impl_plan.md) | خطة معالجة الملاحظات المعمارية v2 وملفات مراحلها | مكتملة/مؤرشفة |

## قواعد الإغلاق والأرشفة

- توثيق إغلاق المراحل من `P1` حتى `P13` محفوظ كتقارير `P*-completion-report.md` داخل `docs/ard/` (سياق تاريخي لأدلة الإغلاق).
- توثيق إغلاق المراحل من `P14` فصاعداً يعتمد على سجلات `ARD-Pxx-yy.md` داخل `docs/ard/` بوصفها أدلة الإغلاق النشطة، مع اعتماد [../CURRENT_PROJECT_STATUS.md](../CURRENT_PROJECT_STATUS.md) كمصدر الحقيقة الوحيد للحالة الحالية.
- حقل `Commit: غير متاح` في سجلات `ard/` يعني أن سجل الإغلاق كُتب كلقطة مهمة قبل تثبيت الالتزام على `main`؛ ويُستدل على الالتزام النهائي من حالة المستودع/سجل الحالة المعتمد.
- أي ملف يُنقل إلى `docs/archive/` يجب أن يحمل شارة أرشفة (`> [!NOTE]`) تشير إلى البديل/المرجع المعتمد.
- تحفظ الخطط قيد التنفيذ في [`plans/`](./plans/)؛ وعند اكتمالها تُنقل الخطة وجميع ملفات مراحلها إلى [`archive/plans/`](./archive/plans/) وتُحدّث الروابط وسجل هذا الدليل.

## هرمية مصادر الحقيقة (مصدر الحقيقة المعتمد)

عند أي تعارض، يُعتد بالترتيب التالي (من الأعلى للأسفل):

1. **العقود والشفرة والمنظومة الفعلية**: `go.mod`، الشيفرة تحت `internal/` و`cmd/`، الهجرات `migrations/`، عقود `docs/api/`.
2. **حالة المشروع المعتمدة**: [`../CURRENT_PROJECT_STATUS.md`](../CURRENT_PROJECT_STATUS.md) (وفق `PSG-001`).
3. **المواصفات النشطة**: [`specifications/`](./specifications/) و[`architecture/`](./architecture/) (بما فيها UFIS).
4. **أدلة التشغيل النشطة**: [`operations/`](./operations/).
5. **المدخل التعريفي**: [`../README.md`](../README.md) (ملخص تنفيذي + تشغيل سريع، وليس سجل حالة تفصيلي).
6. **الأرشيف وسجلات الإغلاق**: [`archive/`](./archive/) و[`ard/`](./ard/) (سياق تاريخي/أدلة، وليست مصدر حالة حالية).

## الملكية ودورة المراجعة (Ownership Matrix)

| النطاق | المالك المسؤول (Role) | محفّز المراجعة |
| --- | --- | --- |
| `api/` | Backend/API Owner | أي تغيير في مسارات/عقود `cmd/api` أو `internal/admin` |
| `architecture/`, `specifications/` | Architecture/Domain Owner | أي تغيير عقد/سلوك/ثوابت (FSM، Money، UFIS) |
| `operations/` | Operations/SRE Owner | أي تغيير نشر/تشغيل/مراقبة/ترحيل |
| `analysis/`, `analysis/evaluation/` | Tech Lead / Reviewer | عند التقييم المرحلي أو مراجعة ما بعد الإصدار |
| `ard/` | Delivery/Phase Owner | عند إغلاق أي مرحلة/مهمة |
| `archive/` | Docs Maintainer | نقل فقط (مع ختم أرشفة وتحديث الروابط) |
| `../README.md`, `../CURRENT_PROJECT_STATUS.md` | Tech Lead + Product/Delivery | كل مرحلة مكتملة أو تغيير حالة اعتماد |

## قالب ترويسة قياسي للوثائق الجديدة

```md
# <عنوان الوثيقة>

- **الحالة:** مسودة | نشط | معتمد | مؤرشف
- **المالك:** <Role/Team>
- **آخر مراجعة:** YYYY-MM-DD
- **المصدر المعتمد (Canonical Source):** <رابط نسبي>
- **النطاق:** <ما الذي تغطيه الوثيقة>
```

## قواعد قابلية النقل (Portability)

- روابط نسبية فقط داخل `README.md` و`CURRENT_PROJECT_STATUS.md` و`docs/`.
- يُمنع الروابط المحلية المطلقة (مخطط `file:`) والمسارات المطلقة لنظام الملفات (`/Users/...` أو ما يماثلها على Linux).
- عند نقل/إعادة تسمية ملف: حدّث كل الروابط الواردة والصادرة، ثم شغّل فحص الروابط.
