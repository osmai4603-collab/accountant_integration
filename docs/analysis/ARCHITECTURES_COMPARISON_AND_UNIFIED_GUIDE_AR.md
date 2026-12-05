# الدليل الموحد والمقارنة الشاملة: المعمارية النظيفة، البصلية، السداسية والمعماريات المشابهة

- **تاريخ الإعداد:** 2026-12-04
- **نوع الوثيقة:** مرجع معماري موحّد يجمع ويقارن بين الدراسات المستقلة المعتمدة على المصادر الرسمية
- **الدراسات المستقلة المرجعية:**
  - المعمارية النظيفة: [CLEAN_ARCHITECTURE_OFFICIAL_RESEARCH_AR.md](../references/architectures/CLEAN_ARCHITECTURE_OFFICIAL_RESEARCH_AR.md)
  - المعمارية البصلية: [ONION_ARCHITECTURE_OFFICIAL_RESEARCH_AR.md](../references/architectures/ONION_ARCHITECTURE_OFFICIAL_RESEARCH_AR.md)
  - المعمارية السداسية: [HEXAGONAL_ARCHITECTURE_OFFICIAL_RESEARCH_AR.md](../references/architectures/HEXAGONAL_ARCHITECTURE_OFFICIAL_RESEARCH_AR.md)
  - المعماريات المشابهة والبديلة: [SIMILAR_AND_COMPLEMENTARY_ARCHITECTURES_OFFICIAL_RESEARCH_AR.md](../references/architectures/SIMILAR_AND_COMPLEMENTARY_ARCHITECTURES_OFFICIAL_RESEARCH_AR.md)
- **مراجع سياقية ذات صلة في المشروع:** [ddd-study-ar.md](../references/ddd-study-ar.md)، [modular-monolith-guide-ar.md](../references/modular-monolith-guide-ar.md)، [architecture-verification-guide-ar.md](../references/architecture-verification-guide-ar.md)

---

## الفهرس

1. [الخلاصة التنفيذية: العائلة المعمارية الواحدة](#1-الخلاصة-التنفيذية-العائلة-المعمارية-الواحدة)
2. [مقارنة الفروق الجوهرية بين المعماريات الثلاث](#2-مقارنة-الفروق-الجوهرية-بين-المعماريات-الثلاث)
3. [خريطة تقابل المكونات والمصطلحات](#3-خريطة-تقابل-المكونات-والمصطلحات)
4. [المشكلة المشتركة، الحاجة، والفائدة لكل معمارية](#4-المشكلة-المشتركة-الحاجة-والفائدة-لكل-معمارية)
5. [آلية العمل الموحدة واتجاه التبعيات](#5-آلية-العمل-الموحدة-واتجاه-التبعيات)
6. [القواعد الحاكمة المشتركة والخاصة بكل معمارية](#6-القواعد-الحاكمة-المشتركة-والخاصة-بكل-معمارية)
7. [دورة الحياة عبر المعماريات الثلاث](#7-دورة-الحياة-عبر-المعماريات-الثلاث)
8. [مقارنة الإيجابيات والسلبيات والمخاطر](#8-مقارنة-الإيجابيات-والسلبيات-والمخاطر)
9. [دليل القرار الهندسي: متى وأين نستخدم كل معمارية؟](#9-دليل-القرار-الهندسي-متى-وأين-نستخدم-كل-معمارية)
10. [موقع المعماريات المشابهة والبديلة في الصورة الكاملة](#10-موقع-المعماريات-المشابهة-والبديلة-في-الصورة-الكاملة)
11. [إسقاط تطبيقي موجز على بيئة المشروع](#11-إسقاط-تطبيقي-موجز-على-بيئة-المشروع)
12. [المصادر الرسمية والموثوقة](#12-المصادر-الرسمية-والموثوقة)

---

## 1. الخلاصة التنفيذية: العائلة المعمارية الواحدة

تُجمع المصادر الرسمية (أليستر كوكبيرن، جيفري باليرمو، روبرت مارتن، وتوثيق **Microsoft Learn**) على أن **المعمارية السداسية (`Hexagonal`)** و**المعمارية البصلية (`Onion`)** و**المعمارية النظيفة (`Clean`)** ليست فلسفات متناحرة، بل هي **ثلاث صياغات متقاربة لعائلة معمارية واحدة تُعرف بالمعماريات المتمركزة حول المجال (`Domain-Centric Architectures`)**.

ظهرت جميعها رداً على فشل **المعمارية الطبقية التقليدية (`Top-Down N-Tier Layered`)** التي تضع قاعدة البيانات في القاع وتجعل منطق الأعمال أسيراً لها ولأطر الويب. ولهذا تشترك الثلاث في **قانون واحد لا يتغير**:

> **منطق الأعمال الجوهري يقع في المركز، والتفاصيل التقنية (الويب، واجهة المستخدم، قاعدة البيانات، الوسطاء الخارجيون) تقبع عند المحيط الخارجي، وجميع تبعيات الشيفرة المصدرية تشير إلى الداخل فقط عبر عكس التبعية (`DIP`).**

أما الفروق بينها فتكمن في **محور التقسيم البصري والمفاهيمي**، و**درجة التفصيل المفروضة داخل النواة**، و**أسلوب نمذجة نقاط العبور والتوصيل**.

---

## 2. مقارنة الفروق الجوهرية بين المعماريات الثلاث

| وجه المقارنة | المعمارية السداسية (`Hexagonal` / `Ports & Adapters`) | المعمارية البصلية (`Onion Architecture`) | المعمارية النظيفة (`Clean Architecture`) |
| :--- | :--- | :--- | :--- |
| **المبتكر وسنة النشر الرسمية** | أليستر كوكبيرن (`2005`، مع تطوير `2024` مع غاريدو دي باز) | جيفري باليرمو (`2008`، ومراجعة `2013`) | روبرت مارتن (`2012` مقالة، `2017` كتاب) |
| **الاستعارة البصرية الأساسية** | مضلع سداسي (**الداخل** مقابل **الخارج**) عبر منافذ ومحولات | دوائر متحدة المركز (**طبقات البصلة** حول نموذج المجال) | أربع دوائر متحدة المركز + تدفق تحكم قاطع (`Flow of Control`) |
| **المحور الهندسي الرئيسي** | **التناظر بين قنوات القيادة والقنوات المدفوعة** (`Driving` مقابل `Driven`) | **اتجاه الترابط نحو المركز** وتحرير نموذج المجال من قاعدة البيانات | **قاعدة الاعتماد** وفصل سياسات المؤسسة عن سياسات التطبيق والتفاصيل |
| **التقسيم الداخلي المفروض على النواة** | **مرن جداً**؛ لا تفرض تقسيماً داخلياً محدداً داخل السداسي | **3 حلقات واضحة في النواة:** `Domain Model` <- `Domain Services` <- `Application Services` | **حلقتان صريحتان في النواة:** `Entities` <- `Use Cases / Interactors` |
| **نموذج التفاعل مع الخارج** | **منافذ (`Driving/Driven Ports`)** + **محولات (`Primary/Secondary Adapters`)** | **واجهات معرّفة في النواة** + **طبقة خارجية موحّدة (`Infrastructure / UI / Tests`)** | **واجهات `Input/Output Ports` و`Gateways`** + `Controllers / Presenters / Gateways` |
| **تمثيل طبقة العرض (`UI / Formatting`)** | مجرد `Driving Adapter` على اليسار يتعامل مع المنفذ القيادي | تقع في الحلقة الخارجية (`UI`) وتستدعي `Application Services` | تفصل بدقة بين `Controller` (إدخال) و`Presenter + ViewModel` (إخراج) و`Humble View` |
| **درجة التداخل مع `DDD`** | محايدة؛ تندمج ممتازاً مع `DDD` أو غيره، وتُعد `ACL` مثالاً نموذجياً فيها | **مبنية أصلاً على لغة `DDD`** (`Domain Model`, `Domain Services`, `Application Services`) | متوافقة مع `DDD`؛ لكن مصطلح `Entities` عند مارتن أعم من `DDD Entity` |
| **البيانات العابرة للحدود** | كائنات النواة أو `DTOs` مجردة من تقنيات المحولات عند عقود المنافذ | كائنات/نماذج `Application Core` مع حظر تسرب أنواع `ORM/SQL` | **قاعدة صارمة:** هياكل بيانات بسيطة ومعزولة فقط (`RequestModel / ResponseModel`) |
| **مستوى البيروقراطية الأولية (`Ceremony`)** | **منخفض إلى متوسط** (حسب بساطة تنظيم الداخل) | **متوسط** (يتطلب فصل Domain عن Application وواجهات المستودعات) | **مرتفع نسبياً** عند التطبيق الحرفي الكامل (`Interactor + Input/Output Ports + Presenter`) |

---

## 3. خريطة تقابل المكونات والمصطلحات

كثيراً ما يسبب اختلاف التسميات بين المعماريات الثلاث إرباكاً للمطورين؛ يوضح الجدول الآتي التقابل الدقيق للمفاهيم عبرها (ومع المعمارية الصريحة):

| الدور الوظيفي في النظام | المعمارية السداسية (`Hexagonal`) | المعمارية البصلية (`Onion`) | المعمارية النظيفة (`Clean`) | المعمارية الصريحة (`Explicit`) |
| :--- | :--- | :--- | :--- | :--- |
| **جوهر قواعد الأعمال المستقلة** | داخل السداسي (`Domain` داخل `Core`) | `Domain Model` + `Domain Services` | `Entities` (`Enterprise Business Rules`) | `Domain Layer` |
| **تنسيق سيناريوهات وحالات التطبيق** | داخل السداسي (`Application` / منفّذ `Driving Port`) | `Application Services` | `Use Cases / Interactors` | `Application Services / Command & Query Handlers` |
| **عقد دخول الطلبات للنواة** | `Driving / Primary Port` | الواجهات العامة لـ `Application Services` | `Input Port` + `RequestModel` | `Command / Query / Port` |
| **محول الدخول (ويب / طابور / CLI / اختبار)** | `Driving / Primary Adapter` | `User Interface / API Controllers / Tests` | `Controller` (+ `Web Framework`) | `UI / Web / Console / Driving Adapters` |
| **تنسيق مخرجات الاستجابة** | داخل `Driving Adapter` غالباً | داخل `UI / API` غالباً | `Output Port` -> `Presenter` -> `ViewModel` | `Presenter / Response Mapper` |
| **عقد احتياج النواة للتخزين أو خارج** | `Driven / Secondary Port` | `Core Interfaces` (`IRepository`, `IGateway`) | `Gateway Interface` (في حلقة `Use Cases`) | `Outbound Port / Repository Interface` |
| **تنفيذ التخزين والتكامل الخارجي** | `Driven / Secondary Adapter` | `Infrastructure` (`Repo Impl / Gateways`) | `Gateway Impl` (في `Interface Adapters`) + `DB` (`L4`) | `Persistence / External Driven Adapters` |
| **نقطة تجميع وحقن الاعتماديات** | `Configurator` (`Configurable Dependency`) | `IoC Container / Composition Root` (خارج النواة) | `The Main Component` (أقصى الخارج) | `Dependency Injection / Composition Root` |

---

## 4. المشكلة المشتركة، الحاجة، والفائدة لكل معمارية

### 4.1 المشكلة الجذرية المشتركة

تعالج المعماريات الثلاث معضلة واحدة في هندسة البرمجيات المؤسسية: **تحرير قواعد الأعمال (`Domain & Application Logic`) من التبعية لتفاصيل البنية التحتية (`Databases, Web Frameworks, UI, Third-Party APIs`)** لمنع تآكل النظام (`Big Ball of Mud`) وتسريع الاختبار وإطالة العمر التشغيلي للبرمجية.

### 4.2 التركيز الخاص لكل معمارية

- **ما تحلّه السداسية بتميز:** مشكلة **عدم التناظر في قنوات التشغيل**؛ كيف يُقاد التطبيق بالطريقة نفسها من مستخدم حقيقي أو اختبار آلي أو سكريبت دفعي أو طابور رسائل، مع عزل تام عن أجهزة التشغيل وقواعد البيانات.
- **ما تحلّه البصلية بتميز:** مشكلة **تسلل التبعية المتعدية لقاعدة البيانات (`Transitive Coupling to DB`)** في المعماريات الطبقية التقليدية، وبناء تطبيقات مؤسسية طويلة العمر حول نموذج كائنات مستقل (`DDD`).
- **ما تحلّه النظيفة بتميز:** مشكلة **التداخل بين سياسات المؤسسة (`Entities`) وسير عمل التطبيق (`Use Cases`) ومحوّلات التوصيل (`Controllers/Presenters/Gateways`)**، وتأسيس إطار حوكمة صارم لتأجيل القرارات التقنية (`Deferring Decisions`).

---

## 5. آلية العمل الموحدة واتجاه التبعيات

تعمل المعماريات الثلاث بالآلية الهندسية نفسها في جوهرها: **تعارض اتجاه التبعية المصدرية مع اتجاه تدفق التحكم الخارجي عبر مبدأ عكس التبعية (`DIP`)**.

```mermaid
flowchart LR
    subgraph EXT_IN["الفاعلون وقنوات الدخول (خارج النواة)"]
        REQ["HTTP / CLI / Queue / Automated Test"]
        IN_AD["Driving Adapter / Controller"]
        REQ --> IN_AD
    end

    subgraph CORE["النواة المعزولة (Zero External Dependencies)"]
        IN_PORT["Driving / Input Port (Interface)"]
        APP["Use Case / Application Service"]
        DOM["Entities / Domain Model & Domain Services"]
        OUT_PORT["Driven / Gateway Port (Interface)"]
        IN_PORT --> APP
        APP --> DOM
        APP --> OUT_PORT
    end

    subgraph EXT_OUT["الخدمات الخارجية والتخزين (خارج النواة)"]
        OUT_AD["Driven Adapter / Gateway / Repository Impl"]
        DB["PostgreSQL / External Engine / Broker"]
        OUT_AD --> DB
    end

    IN_AD -->|"1. يستدعي للداخل"| IN_PORT
    OUT_AD -.->|"2. ينفذ الواجهة بالاعتماد للداخل (DIP)"| OUT_PORT
```

1. **في وقت الترجمة (`Compile Time`):** جميع الحزم الخارجية (الويب، قاعدة البيانات، المحولات) **تعتمد على النواة (`Inward`)**؛ ولا تستورد النواة أياً منها.
2. **في وقت التشغيل (`Runtime`):** يتدفق التحكم من الخارج -> الداخل -> الخارج عبر حقن التنفيذات في الواجهات داخل **`Composition Root / Main`**.

---

## 6. القواعد الحاكمة المشتركة والخاصة بكل معمارية

### 6.1 القواعد الذهبية السبع المشتركة (شروط صحة أي معمارية متمركزة حول المجال)

1. **قاعدة الاعتماد الصفرية للداخل:** لا تستورد حزم النواة والمجال أي إطار ويب أو محرك قاعدة بيانات أو SDK خارجي.
2. **ملكية العقود والواجهات للداخل:** تعرّف النواة المنافذ والواجهات بمفرداتها واحتياجاتها، لا بلغة المكتبات الخارجية.
3. **نقاء النماذج وعزل الحدود:** لا تمر صفوف SQL أو نماذج ORM أو كائنات HTTP إلى داخل القلب، ولا تعبر كيانات المجال الغنية مباشرةً إلى قوالب العرض دون ترجمة مناسبة.
4. **مركزية التجميع (`Composition Root` خارج النواة):** إنشاء المحولات وحقنها يتم عند نقطة الإقلاع فقط (`Main` / `Configurator`).
5. **محولات نحيفة خالية من منطق الأعمال (`Humble Adapters`):** المحوّل يترجم البروتوكول فقط ولا يقرّر سياسات الأعمال.
6. **اختبارية كاملة في الذاكرة:** إمكانية بناء وتشغيل واختبار النواة وقواعدها كاملةً دون قاعدة بيانات حقيقية أو شبكة.
7. **حوكمة آلية مستمرة:** فحص اتجاهات الاستيراد ومنع الدورات بالتحليل الساكن أو الاختبارات المعمارية (`Fitness Functions`).

### 6.2 القواعد الفارقة الخاصة بكل معمارية

- **في النظيفة (`Clean`):** فصل صريح بين **`Entities`** و**`Use Cases`** (لا تعتمد `Entities` على `Use Cases`)، واستخدام **هياكل بيانات بسيطة معزولة** عبر كل حلقة، وتطبيق نمط **`Humble Object`** عبر **`Output Port -> Presenter -> ViewModel`**.
- **في البصلية (`Onion`):** الالتزام الصريح بـ **الأركان الأربعة لباليرمو**، وإبراز التدرج بين **`Domain Model`** و**`Domain Services`** و**`Application Services`**.
- **في السداسية (`Hexagonal`):** التمييز الثنائي الصارم بين **`Driving/Primary`** و**`Driven/Secondary`**، واستقلالية الاختبار عبر وجود محوّل قيادي ومحوّل مدفوع ذاكريين متكافئين لكل منفذ، دون إلزام بهيكل داخلي جامد داخل السداسي.

---

## 7. دورة الحياة عبر المعماريات الثلاث

تتفق المعماريات الثلاث في حقيقة تأصيلية مهمة: **ليست أياً منها منهجية إدارة دورة حياة برمجيات (`SDLC`)**، لكنها تتقاطع مع «دورة الحياة» في **ثلاثة أبعاد عملية واضحة**:

| البُعد | المعمارية النظيفة (`Clean`) | المعمارية البصلية (`Onion`) | المعمارية السداسية (`Hexagonal`) |
| :--- | :--- | :--- | :--- |
| **1. دورة حياة الطلب وقت التشغيل (`Runtime Flow`)** | `Framework -> Controller -> InputPort -> Interactor <-> Entity & Gateway -> OutputPort -> Presenter -> View` | `UI/API -> Application Service <-> Domain Service/Model & Core Repo Interface -> Infra Impl -> DB` | `Primary Actor -> Driving Adapter -> Driving Port -> Core -> Driven Port -> Driven Adapter -> Secondary Actor` |
| **2. دورة حياة التبني والتطور (`Evolution Lifecycle`)** | تبدأ بتأجيل تفاصيل DB/Web وبناء النواة؛ وتحافظ على القواعد عبر `Fitness Functions` وتسمح باستبدال الحلقات الخارجية | مصممة لأنظمة طويلة العمر تتبدل تقنياتها الخارجية بمرور السنوات مع بقاء `Application Core` مستقراً | تبدأ غالباً بتطوير واختبار النواة بـ `In-Memory Adapters` ثم توصيل المحولات الحقيقية وإضافة القنوات الجديدة تدريجياً |
| **3. دورة حياة الكائنات والاعتماديات (`Object/DI Lifetimes`)** | تُدار في مكون **`Main`** أقصى الخارج | تُدار عبر **`IoC Container`** (`Singleton`, `Scoped`, `Transient`) في الحافة الخارجية | تُدار عبر **`Configurator / Composition Root`** (`Configurable Dependency`) عند الإقلاع والإغلاق |

---

## 8. مقارنة الإيجابيات والسلبيات والمخاطر

### 8.1 الموازنة العامة للمعماريات الثلاث

- **المزايا المشتركة:** عزل ممتاز، اختبار سريع بلا بنية تحتية، استقلالية عن التقنيات والمزودين، حماية عالية لقلب الأعمال، قابلية صيانة طويلة الأمد.
- **العيوب والمخاطر المشتركة:** كلفة التأسيس الأولي (`Boilerplate`، تعدد الملفات والمحولات، `DTO Mapping`)، خطر المبالغة الهندسية (`Over-engineering`) في مشاريع `CRUD` البسيطة، وزيادة التتبع غير المباشر (`Indirection`).

### 8.2 مقارنة المقايضات (`Trade-offs`) بين الثلاث

| معيار التقييم | السداسية (`Hexagonal`) | البصلية (`Onion`) | النظيفة (`Clean`) |
| :--- | :---: | :---: | :---: |
| **وضوح حدود الإدخال والإخراج والقنوات** | ممتازة جداً | جيدة | ممتازة |
| **وضوح التنظيم الداخلي للمجال دون معمارية مساعدة** | منخفضة (تحتاج `DDD` أو غيره للداخل) | عالية (`Domain / Services / App`) | عالية جداً (`Entities / UseCases`) |
| **المرونة وخفة الهيكلة في لغات مثل Go وPython** | ممتازة جداً | جيدة | متوسطة (قد تتثاقل حرفياً) |
| **الانسجام مع حاويات `IoC` في `.NET` و`Java`** | عالية | ممتازة جداً | عالية |
| **خطر الإفراط في الطبقات والـ `Boilerplate`** | منخفض إلى متوسط | متوسط | متوسط إلى مرتفع |

---

## 9. دليل القرار الهندسي: متى وأين نستخدم كل معمارية؟

### 9.1 خوارزمية الاختيار العملي (`Decision Tree`)

```mermaid
flowchart TD
    START["تقييم المشروع / الخدمة"] --> Q1{"هل المنطق التجاري معقد أم بسيط (CRUD)؟"}
    Q1 -->|"بسيط / مؤقت / CRUD"| SIMPLE["طبقات بسيطة أو Transaction Script أو VSA خفيفة"]
    Q1 -->|"معقد / قواعد عمل حرج / عمر طويل"| Q2{"هل تتعدد قنوات الإدخال أو التكاملات الخارجية والأنظمة الإرثية؟"}
    Q2 -->|"نعم: تكاملات/قنوات متعددة أو Go/Serverless"| HEX_REC["اختر المعمارية السداسية (Ports & Adapters) + DDD استراتيجي للداخل"]
    Q2 -->|"لا / تركيز داخلي على نموذج مجال غني"| Q3{"هل تريد فصلاً صارماً لـ Use Cases وPresenters عبر منصات متعددة؟"}
    Q3 -->|"نعم: قواعد مؤسسة مستقلة + واجهات/عرض متعدد"| CLN_REC["اختر المعمارية النظيفة (Clean Architecture)"]
    Q3 -->|"تركيز على نموذج DDD وخدمات تطبيق موحدة (.NET/Java)"| ONI_REC["اختر المعمارية البصلية (Onion Architecture)"]
    Q2 -->|"النظام غني بميزات مستقلة وقراءات متنوعة"| VSA_REC["فكّر في Vertical Slice + CQRS مع نواة مجال معزولة"]
```

### 9.2 أين نستخدمها؟ (المستوى المعماري والقطاعات)

1. **مستوى التطبيق في هندسة النظام:**
   - تُستخدم الثلاث على مستوى **الخدمة أو الوحدة المستقلة (`In-the-small`)** وليس بديلاً عن معمارية التوزيع (`Macro-Architecture`).
   - في الأنظمة المتوسطة والكبيرة الموحدة النشر: **اقرن `Modular Monolith` على المستوى الكلي مع `Hexagonal` أو `Onion` أو `Clean` بالداخل**.
   - في الأنظمة الموزعة: استخدمها **داخل كل `Microservice` ذي منطق أعمال جوهري** (مع تجنب فرضها على خدمات التمرير البحتة).
2. **أين تتفوق كل واحدة عملياً؟**
   - **السداسية (`Hexagonal`):** طبقات التكامل (`Integration Layers`)، خدمات `Serverless / AWS Lambda`، الأنظمة المالية والمحاسبية المتصلة بمصادر ومحركات خارجية، والخدمات المكتوبة بلغات مباشرة مثل **Go** و**Rust**.
   - **البصلية (`Onion`):** تطبيقات المؤسسات طويلة العمر المبنية بـ **DDD** على منصات **.NET** و**Java Spring** (أنظمة الموارد المؤسسية، البنوك، التأمين، وإدارة سلاسل الإمداد).
   - **النظيفة (`Clean`):** الأنظمة التي تشترك فيها **قواعد مؤسسة موحدة** عبر عدة تطبيقات أو واجهات عرض متباينة (`Web + Mobile + Desktop + CLI`) وتحتاج انضباطاً صارماً في `Use Cases` و`Presenters`.

---

## 10. موقع المعماريات المشابهة والبديلة في الصورة الكاملة

لفهم الصورة الكاملة دون تحيز أعمى للثلاثي الكلاسيكي (المفصل في [SIMILAR_AND_COMPLEMENTARY_ARCHITECTURES_OFFICIAL_RESEARCH_AR.md](../references/architectures/SIMILAR_AND_COMPLEMENTARY_ARCHITECTURES_OFFICIAL_RESEARCH_AR.md)):

- **`BCE / EBI` و`DCI`:** يمثلان الجذور الفكرية والتكتيكية لفصل الكيانات عن سياق حالات الاستخدام.
- **`Screaming Architecture`:** قاعدة إضافية تلزم **كل** المعماريات السابقة بتسمية هيكل المشروع باسم المجال (`Accounting`, `Ingestion`) لا باسم الإطار.
- **`Explicit Architecture`:** الوصفة التركيبية التي توحّد السداسية + البصلية + النظيفة + `DDD` + `CQRS` في مشروع مؤسسي متكامل.
- **`Functional Core, Imperative Shell`:** البديل (أو المكمّل داخل النواة) الذي يستبدل غابة الـ `Mocks` بدوال نقية خالية من الـ `I/O` محاطة بغلاف أمري رقيق.
- **`Vertical Slice Architecture (VSA)`:** الخيار المفضّل عندما يكون الاحتكاك الأكبر في تشتت الميزة الواحدة أفقياً عبر 5 طبقات، أو عند تباين مسار القراءة عن مسار الكتابة.
- **`Microkernel (Plug-in)`:** يكمل السداسية عند الحاجة إلى إضافة/إزالة قدرات وموصلات أعمال ديناميكياً حول نواة ثابتة.

---

## 11. إسقاط تطبيقي موجز على بيئة المشروع

كنموذج عملي موثق في هذا المستودع (وتجنباً للخلط بين التأصيل النظري العام وبين القرار التصميمي المحلي):

- اختارت وثيقة التحقق المحلية ([architecture-verification-guide-ar.md](../references/architecture-verification-guide-ar.md)) ودليل الوحدات ([modular-monolith-guide-ar.md](../references/modular-monolith-guide-ar.md)) ودراسة المجال ([ddd-study-ar.md](../references/ddd-study-ar.md)) اعتماد **المعمارية السداسية (`Hexagonal / Ports & Adapters`)** داخل نمط **`Modular Monolith`** مع **`DDD` الانتقائي** (100% استراتيجي + 20–30% تكتيكي بأسلوب Go المباشر)، بدلاً من المعمارية النظيفة الحرفية ذات الطبقات الأربع و`Presenters` المستقلة لكل عملية.
- السبب الهندسي لهذا الاختيار ينسجم تماماً مع نتائج هذا البحث الرسمي: فطبقة التكامل المحاسبي (`accountant_integration`) بيئة تكامل متعددة الموصلات في اليسار (`Source Connectors`) ومحكومة ببوابة عزل وحيدة (`Engine Gateway — ACL`) وتخزين معزول في اليمين، فتمنحها السداسية أقصى عزل خارجي مع بساطة وهيكلية ملائمة للغة Go.

---

## 12. المصادر الرسمية والموثوقة

1. **Alistair Cockburn (Hexagonal Architecture / Ports and Adapters):**
   - المقالة الرسمية: <https://alistair.cockburn.us/hexagonal-architecture/>
   - بوابة غاريدو دي باز وكوكبيرن: <https://jmgarridopaz.github.io/>
   - *Hexagonal Architecture Explained* (Alistair Cockburn & Juan Manuel Garrido de Paz, 2024).
2. **Jeffrey Palermo (Onion Architecture):**
   - Part 1 (2008): <https://jeffreypalermo.com/2008/07/the-onion-architecture-part-1/>
   - Part 2 (2008): <https://jeffreypalermo.com/2008/07/the-onion-architecture-part-2/>
   - Part 3 (2008): <https://jeffreypalermo.com/2008/08/the-onion-architecture-part-3/>
   - Part 4 – After Four Years (2013): <https://jeffreypalermo.com/2013/08/onion-architecture-part-4-after-four-years/>
3. **Robert C. Martin (Clean Architecture & Screaming Architecture):**
   - The Clean Architecture (2012): <https://blog.cleancoder.com/uncle-bob/2012/08/13/the-clean-architecture.html>
   - Screaming Architecture (2011): <https://blog.cleancoder.com/uncle-bob/2011/09/30/Screaming-Architecture.html>
   - *Clean Architecture: A Craftsman's Guide to Software Structure and Design* (2017).
4. **Microsoft Learn & AWS Prescriptive Guidance (Cloud & Enterprise Official Guides):**
   - Microsoft Common Web Application Architectures: <https://learn.microsoft.com/en-us/dotnet/architecture/modern-web-apps-azure/common-web-application-architectures>
   - AWS Building Hexagonal Architectures on AWS: <https://docs.aws.amazon.com/prescriptive-guidance/latest/hexagonal-architectures/welcome.html>
5. **Martin Fowler, Eric Evans, Herberto Graça, Jimmy Bogard, Gary Bernhardt, Richards & Ford:**
   - Presentation Domain Data Layering: <https://martinfowler.com/bliki/PresentationDomainDataLayering.html>
   - Humble Object: <https://martinfowler.com/bliki/HumbleObject.html>
   - DIP in the Wild: <https://martinfowler.com/articles/dipInTheWild.html>
   - Foreword to *Building Evolutionary Architectures*: <https://martinfowler.com/articles/building-evolutionary-architecture-foreword.html>
   - Domain Language — DDD Reference: <https://domainlanguage.com/ddd/reference/>
   - Explicit Architecture: <https://herbertograca.com/2017/11/16/explicit-architecture-01-ddd-hexagonal-onion-clean-cqrs-how-i-put-it-all-together/>
   - Vertical Slice Architecture: <https://www.jimmybogard.com/vertical-slice-architecture/>
   - Functional Core, Imperative Shell: <https://www.destroyallsoftware.com/screencasts/catalog/functional-core-imperative-shell>
   - Mark Richards & Neal Ford (2020), *Fundamentals of Software Architecture* (O'Reilly).
   - Ivar Jacobson (1992), *Object-Oriented Software Engineering: A Use Case Driven Approach*.
   - Trygve Reenskaug & James O. Coplien (2009), *The DCI Architecture* (Artima).
