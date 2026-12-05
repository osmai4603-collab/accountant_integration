# دليل وثائق المشروع (`docs/`)

هذا الدليل يحدد خريطة الوثائق، مصدر الحقيقة، والملكية. أي وثيقة جديدة أو منقولة يجب أن تحافظ على الروابط النسبية وتُحدَّث هنا عند الحاجة.

## خريطة المجلدات

| المجلد | الغرض | الحالة |
| --- | --- | --- |
| [`api/`](./api/) | عقود OpenAPI (`admin`/`inbound`) | نشط (مصدر عقد الواجهة) |
| [`architecture/`](./architecture/) | التصميم المعماري ومواصفات الحدود/UFIS | نشط (مرجعي معماري) |
| [`specifications/`](./specifications/) | الثوابت الوظيفية والتقنية والهندسية | نشط (معياري) |
| [`operations/`](./operations/) | أدلة التشغيل/الإدارة/الترحيل (runbooks) | نشط (تشغيلي) |
| [`references/`](./references/) | مراجع داعمة ومعايير كتابة | نشط/مرجعي |
| [`analysis/`](./analysis/) | تحليلات وبحوث وتقييمات | نشط (تاريخي/تحليلي) |
| [`analysis/evaluation/`](./analysis/evaluation/) | تقارير التقييم | نشط (أحدث تقييم: `PROJECT_EVALUATION_P21_AR.md`) |
| [`ard/`](./ard/) | سجلات قرارات/أدلة إغلاق المراحل | نشط (سجل أدلة) |
| [`archive/`](./archive/) | وثائق تاريخية مؤرشفة (لا تُستخدم كمصدر حالة) | مؤرشف |
| [`archive/analysis/`](./archive/analysis/) | تحليلات/تقييمات سابقة مؤرشفة | مؤرشف |
| [`archive/plans/`](./archive/plans/) | خطط تنفيذ منتهية (`P1`–`P21` وغيرها) | مؤرشف/مكتمل |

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
- يُمنع `file://` والمسارات المطلقة المحلية.
- عند نقل/إعادة تسمية ملف: حدّث كل الروابط الواردة والصادرة، ثم شغّل فحص الروابط.
