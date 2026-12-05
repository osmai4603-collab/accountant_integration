# التصميم الموجّه بالمجال (DDD) لمكونات طبقة التكامل المحاسبي (`accountant_integration`)

- **تاريخ الإعداد:** 2026-12-02
- **المواصفة المرجعية:** [INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md](../../architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md)
- **المرجع النظري لـ DDD:** [ddd-study-ar.md](../../references/ddd-study-ar.md)
- **أبحاث المكونات المعتمدة:** مجلد [docs/analysis/](../) (10 أبحاث رسمية للمكونات + التحليل التكاملي مع `accountant_engine`)

> **ملاحظة تموضع المراجع (G2):** تُعدّ وثائق `docs/references/ddd-*` مراجع نظرية/ورش عمل عامة، بينما تمثل ملفات `docs/analysis/ddd-components/` التطبيق التكتيكي/الاستراتيجي لمفاهيم DDD على مكونات هذا المشروع تحديداً.

---

## 1. الفلسفة المعمارية: DDD الانتقائي (100% استراتيجي + 20–30% تكتيكي)

يعتمد هذا التصميم مبدأً هندسياً صارماً مستخلصاً من [ddd-study-ar.md](../../references/ddd-study-ar.md): **التصميم الاستراتيجي هو الأساس الذي يحمي النظام من التشوه (`Big Ball of Mud`)، بينما يُطبّق التصميم التكتيكي بقدرٍ منضبط ومحدود يتناسب مع طبيعة لغة Go.**

| المستوى | نسبة الاعتماد | ما نأخذه ونلتزم به | ما نتجنبه عمداً (لتفادي التعقيد المصطنع) |
| :--- | :---: | :--- | :--- |
| **DDD الاستراتيجي (Strategic DDD)** | **100%** | • فصل مساحة المشكلة عن مساحة الحل.<br>• تصنيف المجالات الفرعية (`Core` / `Supporting` / `Generic`).<br>• تعريف **السياقات المحدودة (`Bounded Contexts`)**.<br>• رسم **خريطة السياقات (`Context Map`)** وتثبيت **`ACL`** لحماية المجال والمحرك.<br>• تثبيت **اللغة المشتركة (`Ubiquitous Language`)** حرفياً في الوثائق وأسماء Go. | التوحيد القسري للنماذج بين الأنظمة القطاعية وطبقة التكامل والمحرك المحاسبي. |
| **DDD التكتيكي (Tactical DDD)** | **20–30%** | 1. **كائنات القيمة (`Value Objects`):** غير قابلة للتغيير، تمنع *Primitive Obsession* وتحمي الدقة المالية والعملات والهويات.<br>2. **آلة حالة منضبطة (`State Machine`):** تضبط دورة حياة الحدث والانتقالات المسموح بها وقواعد التزامن.<br>3. **المنافذ والمحولات (`Ports & Adapters`):** عزل طبقة المجال عن PostgreSQL وHTTP و`accountant_engine`. | • هياكل `Aggregate` العملاقة أو المتداخلة.<br>• طبقات `Factory` و`Specification` و`Repository` الثقيلة لكل جدول.<br>• نواقل أحداث داخلية معقدة (`In-Memory Event Bus`) داخل العملية الواحدة.<br>• بقية التدفقات تُكتب بأسلوب **Go المباشر والواضح** (`struct` + دوال واضحة + `error` صريح). |

---

## 2. فهرس وثائق التحليل داخل `docs/analysis/ddd-components/`

لشمولية التحليل وتغطيته لجميع المكونات العشرة وقواعد عملها ومخططاتها، تم تقسيمه إلى الوثائق الآتية:

| الملف | المحتوى الرئيسي | المكونات المغطاة |
| :--- | :--- | :--- |
| **[01-STRATEGIC-DDD-AND-CONTEXT-MAP.md](./01-STRATEGIC-DDD-AND-CONTEXT-MAP.md)** | التصميم الاستراتيجي 100%: تصنيف المجالات، السياقات المحدودة، خريطة السياقات (`Context Map`)، مخطط المكونات، واللغة المشتركة (`Ubiquitous Language`). | جميع المكونات + الأنظمة الخارجية + `accountant_engine` |
| **[02-DOMAIN-RULES-INGESTION-AND-CONTRACTS.md](./02-DOMAIN-RULES-INGESTION-AND-CONTRACTS.md)** | تحليل الحدود، السياقات، وقواعد العمل التفصيلية لبوابة الدخول واللغة المنشورة. | `2.1 Source Connectors`، `2.2 Ingestion`، `2.3 Canonical Contracts` |
| **[03-DOMAIN-RULES-PROCESSING-CORE.md](./03-DOMAIN-RULES-PROCESSING-CORE.md)** | تحليل الحدود، السياقات، وقواعد العمل التفصيلية لنواة المعالجة والتنسيق وآلة الحالة. | `2.4 Normalization`، `2.5 Validation`، `2.6 Identity, Routing & Mapping`، `2.7 Lifecycle Orchestration` |
| **[04-DOMAIN-RULES-GATEWAY-RELIABILITY-AND-GOVERNANCE.md](./04-DOMAIN-RULES-GATEWAY-RELIABILITY-AND-GOVERNANCE.md)** | تحليل الحدود، السياقات، وقواعد العمل التفصيلية للعزل مع المحرك والاعتمادية والرقابة. | `2.8 Engine Gateway (ACL)`، `2.9 Reliability & Recovery`، `2.10 Reconciliation, Security & Control` |
| **[05-TACTICAL-DDD-GO-BLUEPRINT.md](./05-TACTICAL-DDD-GO-BLUEPRINT.md)** | المخطط التنفيذي لـ DDD التكتيكي (20–30%) بلغة Go: Value Objects، State Machine، Ports & Adapters، وربطها بحزم `internal/*`. | التطبيق البرمجي في Go لجميع المكونات |

---

## 3. ملخص سريع لتصنيف المجالات الفرعية (`Subdomains`)

- **المجال الأساسي (`Core Domain`):** قلب القيمة الفريدة لطبقة التكامل — يشمل **العقود الموحدة (`Canonical Contracts`)**، **التطبيع الدلالي (`Normalization`)**، **التحقق الاقتصادي (`Validation`)**، **الهوية والتوجيه والربط المؤرخ (`Identity, Routing & Mapping`)**، **تنسيق دورة الحياة (`Lifecycle Orchestration`)**، و**بوابة المحرك (`Engine Gateway — ACL`)**.
- **المجالات الداعمة (`Supporting Subdomains`):** ضرورية لتشغيل التكامل وحماية موثوقيته — تشمل **الموصلات (`Source Connectors`)**، **الاستيعاب الدائم (`Ingestion`)**، **الاعتمادية والاسترداد (`Reliability & Recovery`)**، و**المطابقة والتحكم الإداري (`Reconciliation & Control`)**.
- **المجالات العامة (`Generic Subdomains`):** قدرات قياسية لا تصنع ميزة تنافسية خاصة — تشمل **المصادقة الأساسية/التوقيع التشفيري القياسي**، **التسجيل والمراقبة (`Logging / Tracing`)**، و**آليات التراجع الزمني القياسية (`Backoff/Jitter`)**؛ يُعتمد فيها على معايير ومكتبات قياسية (`W3C Trace Context`، `HMAC-SHA256`، `RFC 9457`، `pgx`).
