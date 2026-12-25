<div dir="rtl">

# لما حاجة تحصل: دليل السيرفر

الورقة دي ليك إنت يا أحمد، حتى لو صاحي الساعة 3 الفجر. كل حالة ليها قسم لوحدها: تعمل إيه، وتشوف إيه بعدها.

**تلات قواعد:**

1. لو الموقع شغال، مفيش استعجال. اقرا القسم كله الأول.
2. انسخ الأمر زي ما هو. لو طلع لك كلام غير المكتوب هنا، وقّف وصوّر الشاشة.
3. **متبعتش لحد** محتوى الملفات اللي في `env` أو `tls`.

## جات لي رسالة، أروح فين؟

| الكلمة اللي في الرسالة | القسم |
|---|---|
| UptimeRobot بيقول الموقع واقع | [الموقع مبيفتحش](#الموقع-مبيفتحش) |
| `disk` | [المساحة قربت تخلص](#المساحة-قربت-تخلص) |
| `service` وبعدها اسم | [جزء من الموقع واقف](#جزء-من-الموقع-واقف) |
| `backup` أو `backup failed` | [النسخة الاحتياطية مااتعملتش](#النسخة-الاحتياطية-مااتعملتش) |
| `restore-test failed` | [اختبار النسخة فشل](#اختبار-النسخة-فشل) |
| `email-failed` أو `email-waiting` | [الإيميلات مبتوصلش](#الإيميلات-مبتوصلش) |
| `media-waiting` أو `files-not-cleared` | [الملفات متعطلة](#الملفات-متعطلة) |
| `film-stuck` أو `films-waiting` | [فيديو مرفوع واقف](#فيديو-مرفوع-واقف) |
| `media-rules` | [الفيديوهات شغالة على الآيفون بس](#الفيديوهات-شغالة-على-الآيفون-بس) |
| `media-storage` | [الفيديو المرفوع مبيفتحش](#الفيديو-المرفوع-مبيفتحش) |
| `youtube-live` أو `youtube-sync` | [يوتيوب وقف](#يوتيوب-وقف) |
| `clock` | [ساعة السيرفر غلط](#ساعة-السيرفر-غلط) |
| `release-stopped` | [النشر وقف في النص](#النشر-وقف-في-النص) |
| `certificate` وبعدها اسم | [شهادة قربت تنتهي](#شهادة-قربت-تنتهي) |
| GitHub بيقول إن Deploy فشل | [النشر فشل](#النشر-فشل) |

## تدخل السيرفر وتشوف الحالة

كل الأوامر اللي جاية بتتكتب **بعد** الخطوتين دول:

```bash
ssh <اسمك>@<عنوان السيرفر>
```

```bash
sudo -i
```

وده بيقولك إيه اللي شغال:

```bash
/srv/alshimy/releases/current/scripts/release.sh --status
```

**تشوف إيه:** آخر نشر ونتيجته (`live` يعني تمام)، رقم النسخة، وآخر نسخة احتياطية. لو مكتوب
`the maintenance page is on` يبقى الزوار شايفين صفحة الصيانة.

وده بيدوّر على كل الأعطال مرة واحدة:

```bash
/srv/alshimy/releases/current/scripts/host-check.sh
```

**تشوف إيه:** `host-check: fine`، أو سطر لكل عطل. الكلمة الأولى في السطر هي اللي في الجدول فوق.

## الموقع مبيفتحش

1. افتح الموقع من موبايلك على باقة الموبايل، مش الواي فاي. لو فتح، يبقى المشكلة في النت عندك.
2. لو ظاهرة صفحة «الموقع في صيانة قصيرة»: روح لـ [النشر وقف في النص](#النشر-وقف-في-النص).
3. لو ظاهرة صفحة خطأ من Cloudflare فيها رقم 521 أو 522 أو 523: السيرفر نفسه مبيردش. جرّب تدخله.
   - **دخلت:** اكتب الأمر `host-check.sh` اللي فوق وروح للقسم المكتوب.
   - **مدخلتش:** افتح موقع الشركة اللي مأجر منها السيرفر، واعمله Restart. الموقع بيقوم لوحده في دقيقتين.
4. لو الخطأ رقمه 525 أو 526: الشهادة. روح لـ [شهادة قربت تنتهي](#شهادة-قربت-تنتهي).
5. لو السيرفر ضاع خالص: [ترجّع الموقع على سيرفر جديد](#ترجع-الموقع-على-سيرفر-جديد).

## جزء من الموقع واقف

الرسالة فيها اسم الجزء: `postgres` أو `redis` أو `api` أو `worker` أو `web` أو `caddy`. شغّلهم تاني:

```bash
/srv/alshimy/releases/current/scripts/release.sh restart
```

**تشوف إيه:** آخر سطر `is live`. لو طلع لك غير كده، شوف آخر كلام قاله الجزء ده (غيّر `api` للاسم اللي في الرسالة):

```bash
docker logs --tail 50 alshimy-api-1
```

صوّره وابعته للي بيبني. اللوج مفيهوش باسوردات ولا أكواد.

لو الرسالة `restarted … times` يبقى الجزء ده بيقع ويقوم. ده عطل في النسخة: [ارجع للنسخة اللي قبلها](#ترجع-للنسخة-اللي-قبلها).

## تنشر نسخة جديدة

مفيش أوامر. لما التعديل يدخل على `main`:

1. GitHub بيبني النسخة ويجرّبها، ويبعت لك إيميل إنه مستني موافقتك.
2. افتح الإيميل، دوس **Review deployments**، علّم على `production`، ودوس **Approve and deploy**.
3. استنى 3 دقايق.

**تشوف إيه:** علامة صح خضرا، وتحت في الصفحة `result live`. لو علامة حمرا، روح للقسم اللي بعده.

**لو كنت رافع فيديو من شوية:** النشر بيوقّف الفيديو اللي بيتجهّز، وبعده بيبدأ لوحده من الأول. ده بيحصله 3 مرات بس، وبعدها الدرس
هيقول إنه فشل وتدوس **أعد المحاولة**. فلو مش مستعجل، استنى لما الفيديو يجهز وبعدين وافق. تعرف من لوحة التحكم، أو من هنا (هيكتب
`a film is being prepared` لو فيه واحد):

```bash
/srv/alshimy/releases/current/scripts/release.sh --status
```

**قبل ما تدوس Run workflow بإيدك في أي وقت:** بص في **Actions** ← **Deploy**. لو فيه نشر مكتوب عليه `Pending`، استنى لما يخلص.
GitHub بيسيب واحد بس يستنى، فاللي هتشغّله هيلغي اللي قبله، حتى لو بتاعك اترفض بعدها. لو ده حصل هتلاقي القديم مكتوب عليه
`Cancelled`: انشره تاني (Run workflow ← `release`، واكتب رقم النسخة).

## النشر فشل

افتح النشر عند GitHub وبص على آخر سطر:

| مكتوب إيه | يعني إيه | تعمل إيه |
|---|---|---|
| `answers again` | النسخة الجديدة مشتغلتش، والقديمة رجعت لوحدها | مفيش حاجة عليك. ابعت الصفحة للي بيبني |
| `needs the console` | رفض يبدأ، ومغيّرش حاجة | اقرا الجملة اللي بعدها، وشوف الأقسام اللي تحت |
| أي سبب تاني قبل `starting` | نفس الكلام: رفض ومغيّرش حاجة | صلّح السبب المكتوب وانشر تاني |
| `the site needs a person` | صفحة الصيانة شغالة ومحتاجة حد | [صفحة الصيانة رجعت بعد النشر](#صفحة-الصيانة-رجعت-بعد-النشر) |

## ترجع للنسخة اللي قبلها

**الأول** بص في **Actions** ← **Deploy**: لو فيه نشر مستني موافقتك، افتحه ← **Review deployments** ← علّم على `production` ←
**Reject**. من غير كده الرجوع هيفضل واقف وراه.

بعدها من GitHub: **Actions** ← **Deploy** ← **Run workflow** ← اختار `rollback` ← **Run workflow** ← وافق.

أو من السيرفر، وده مبيستناش GitHub:

```bash
/srv/alshimy/releases/current/scripts/release.sh --rollback
```

**تشوف إيه:** `is live` وقدامها رقم النسخة القديمة.

**لو قال `the database is newer`:** النسخة الجديدة غيّرت شكل قاعدة البيانات، فالرجوع هيرجّع البيانات كمان. فوقها هتلاقي
اتكتب كام درس وكام حساب من ساعتها. **دول هيضيعوا.** لو موافق، انسخ الأمر اللي هو كاتبه لك بعد `on the server's console`،
واكتب التاريخ لما يسألك. لو مش موافق، سيبه وكلّم اللي بيبني.

## النشر وقف في النص

ده بيحصل لو السيرفر قفل أو عمل Restart وهو بينشر. الزوار شايفين صفحة الصيانة.

من GitHub اعمل واحدة من الاتنين، وهو هيكمّل من مكانه:

- **انشر نفس النسخة تاني** (Deploy ← Run workflow ← `release`، واكتب رقم النسخة)، أو
- **ارجع**: `rollback` زي القسم اللي فوق.

البيانات بترجع لوحدها زي ما كانت قبل النشر، ومحدش هيسألك عن حاجة.

**تشوف إيه:** `is live` أو `answers again`، والموقع بيفتح.

**لو قال `the maintenance page was taken off by hand`:** حد شال صفحة الصيانة بإيده، فممكن يكون فيه زوار كتبوا حاجة.
لو إنت متأكد إن محدش كتب، رجّع الصفحة وجرّب تاني:

```bash
touch /srv/alshimy/state/page/maintenance
```

**لو قال `the stopped release had opened the site`:** النسخة الجديدة كانت فتحت فعلًا. انشرها هي نفسها تاني، مش الرجوع.

## صفحة الصيانة رجعت بعد النشر

النشر خلص بكلمة `the site needs a person`. النسخة الجديدة سليمة من جوه، بس الزائر مش عارف يوصل لها. فالعطل بين
Cloudflare والسيرفر، ومفيش بيانات رجعت.

1. شوف الشهادات والإعدادات:

   ```bash
   /srv/alshimy/releases/current/scripts/host-check.sh
   ```

2. لو فيه سطر `certificate`، روح لـ [شهادة قربت تنتهي](#شهادة-قربت-تنتهي).
3. افتح Cloudflare ← الدومين ← **SSL/TLS** واتأكد إنه **Full (strict)**، وإن **Authenticated Origin Pulls** شغال.
4. بعد ما العطل يتصلّح، **انشر نفس النسخة تاني**. متعملش `rollback`: هيرفض، لأن فيه حد ممكن يكون كتب حاجة.

**تشوف إيه:** `is live`، والصفحة اختفت.

## النسخة الاحتياطية مااتعملتش

شغّلها بإيدك وشوف بتقف فين:

```bash
/srv/alshimy/releases/current/scripts/backup.sh
```

**تشوف إيه:** `done: daily/` وبعدها التاريخ.

| وقفت عند | السبب |
|---|---|
| `waiting for the lock` | فيه نشر شغال. استنى وجرّب تاني |
| `a release stopped half-way` | [النشر وقف في النص](#النشر-وقف-في-النص) الأول |
| `the copy is less than half as large` | البيانات نقصت فجأة! **متمسحش حاجة**، وكلّم اللي بيبني |
| `uploading` | مفتاح R2 أو Cloudflare نفسه. شوف [cloudflarestatus.com](https://www.cloudflarestatus.com/)، وبعدين [غيّر المفتاح](#تغير-مفتاح-سري) |

## اختبار النسخة فشل

كل يوم اتنين السيرفر بيفتح آخر نسخة ويعدّ اللي فيها. لو فشل، اعمل نسخة جديدة واختبرها:

```bash
/srv/alshimy/releases/current/scripts/backup.sh && /srv/alshimy/releases/current/scripts/restore-test.sh
```

**تشوف إيه:** `can be restored`. لو فشل تاني، كلّم اللي بيبني **في نفس اليوم**: من غير نسخة سليمة مفيش أمان.

## ترجع البيانات من نسخة

بس لو حاجة كبيرة اتمسحت أو اتلخبطت. درس واحد اتمسح بيرجع من لوحة التحكم.

1. شوف النسخ:

   ```bash
   /srv/alshimy/releases/current/scripts/restore.sh --list
   ```

2. اختار واحدة (المثال ده، غيّر الاسم):

   ```bash
   /srv/alshimy/releases/current/scripts/restore.sh --name daily/2026-12-23T010000Z --replace
   ```

   هيسألك عن التاريخ. **كل اللي اتكتب بعد النسخة دي هيضيع.** قبل ما يبدأ بيعمل نسخة من الوضع الحالي لوحده.

3. افتح الموقع تاني. ده نفس الأمر اللي `restore.sh` بيكتبه لك في آخر سطر:

   ```bash
   /srv/alshimy/releases/current/scripts/release.sh "$(basename "$(readlink /srv/alshimy/releases/current)")"
   ```

   متستعملش `restart` هنا: لو النسخة أقدم من شكل قاعدة البيانات الحالي، `restart` هيرفض، والأمر ده بيظبطها الأول.

**تشوف إيه:** `is live`، والدروس اللي كانت ناقصة رجعت.

**الفيديوهات المرفوعة بعد الرجوع لنسخة:** الملفات نفسها مش في النسخة، هي في التخزين.

- فيديو كان جاهز وقت النسخة: بيشتغل عادي.
- فيديو كان لسه بيتجهّز وقت النسخة: لو قال إنه فشل، دوس **أعد المحاولة**، ولو منفعتش ارفعه تاني.
- فيديو اترفع بعد النسخة: مش هتلاقيه في الدرس. ارفعه تاني.
- فيديو شيلته من الدرس بعد النسخة بأكتر من شهر: الدرس هيرجع يشاور عليه وملفه اتمسح خلاص. ارفعه تاني، أو رجّع الدرس ليوتيوب.

**لو قال `does not say whether it holds accounts`:** قاعدة البيانات مردتش، فهو ممسحش حاجة. شوف
[جزء من الموقع واقف](#جزء-من-الموقع-واقف) وجرّب تاني.

**لو فضل يقول كده:** قاعدة البيانات نفسها تالفة. كلّم اللي بيبني الأول، ومتعملش الخطوات دي لوحدك. فكرتها إن القاعدة التالفة
تتركن على جنب باسم تاني من غير ما تتمسح، والنسخة ترجع مكانها:

1. شغّل صفحة الصيانة ووقّف اللي بيكتب:

   ```bash
   touch /srv/alshimy/state/page/maintenance && docker stop alshimy-api-1 alshimy-worker-1
   ```

2. اركن القاعدة التالفة واعمل واحدة فاضية مكانها:

   ```bash
   docker exec alshimy-postgres-1 psql -U alshimy -d postgres -v ON_ERROR_STOP=1 -c 'ALTER DATABASE alshimy RENAME TO alshimy_damaged' -c 'CREATE DATABASE alshimy'
   ```

   **تشوف إيه:** `ALTER DATABASE` وبعدها `CREATE DATABASE`. لو طلع `already exists`، يبقى فيه واحدة مركونة من قبل كده: وقّف وكلّم
   اللي بيبني.

3. رجّع أحدث نسخة. المرة دي مش هيسألك عن التاريخ، ومش هيعمل نسخة من الوضع الحالي. **كل اللي اتكتب بعد النسخة مش هيبقى في
   الموقع**، بس فاضل في القاعدة المركونة، وممكن اللي بيبني يطلّع منها حاجة:

   ```bash
   /srv/alshimy/releases/current/scripts/restore.sh --newest
   ```

4. افتح الموقع بنفس أمر الخطوة 3 اللي فوق (`release.sh`).

متمسحش `alshimy_damaged` بنفسك. اللي بيبني يشيلها بعد ما يتأكد إن كل حاجة رجعت.

## ترجع الموقع على سيرفر جديد

محتاج: سيرفر Ubuntu 24.04 جديد، وبرنامج الباسوردات (فيه مفتاح النسخ)، وساعتين.

1. ادخل السيرفر الجديد كـ `root` بمفتاحك، ونزّل الموقع:

   ```bash
   apt-get update && apt-get install -y git && git clone https://github.com/Owlah2025/alshimy.git /root/alshimy
   ```

2. جهّزه (غيّر الاسم، وحط مفتاح النشر العام بين العلامتين):

   ```bash
   /root/alshimy/deploy/scripts/server-setup.sh --admin <اسمك> --deploy-key 'ssh-ed25519 …'
   ```

   **قبل ما تقفل الشاشة** افتح واحدة تانية وادخل باسمك، وبعدين `sudo -i`.

3. اعمل المفاتيح الجديدة:

   ```bash
   /root/alshimy/deploy/scripts/make-secrets.sh
   ```

4. حط مفتاح النسخ القديم من برنامج الباسوردات مكان الجديد. الصق، وبعدين دوس Enter وCtrl+D:

   ```bash
   cat > /srv/alshimy/env/backup.key
   ```

5. انسخ الأمثلة، واكتب القيم في التلات ملفات:

   ```bash
   cd /root/alshimy/deploy/env && for f in app providers backup; do install -m 600 $f.env.example /srv/alshimy/env/$f.env; done
   ```

   ```bash
   nano /srv/alshimy/env/app.env
   ```

   ```bash
   nano /srv/alshimy/env/providers.env
   ```

   ```bash
   nano /srv/alshimy/env/backup.env
   ```

   في `backup.env` حط في `BACKUP_AGE_RECIPIENT` السطر اللي بيبدأ بـ `age1` من مفتاح النسخ القديم.

6. الشهادتين مع Cloudflare: اعمل [origin و cloudflare](#شهادة-قربت-تنتهي) من القسم بتاعهم.

7. ركّب آخر نسخة كانت شغالة (رقمها في GitHub، في آخر Deploy ناجح):

   ```bash
   /root/alshimy/deploy/scripts/release.sh --install <رقم النسخة>
   ```

8. رجّع البيانات وافتح:

   ```bash
   /srv/alshimy/releases/current/scripts/restore.sh --newest --replace
   ```

   ```bash
   /srv/alshimy/releases/current/scripts/release.sh "$(basename "$(readlink /srv/alshimy/releases/current)")"
   ```

9. في Cloudflare ← **DNS** غيّر عنوان السيرفر للجديد. في GitHub ← **Settings** ← **Environments** ← `production` غيّر
   `DEPLOY_HOST` و`DEPLOY_KNOWN_HOSTS`.

**تشوف إيه:** الموقع بيفتح بكل الدروس. الملفات الصوتية متأثرتش: هي على Cloudflare مش على السيرفر. كل الناس هتسجّل دخول من
جديد.

## المساحة قربت تخلص

شوف مين واخد المساحة:

```bash
df -h /srv/alshimy && docker system df && du -sh /srv/alshimy/* /var/log
```

امسح الصور القديمة. الموقع اللي شغال مش بيتأثر، وآخر النسخ ممكن تتنزل تاني لوحدها:

```bash
docker image prune --all --force --filter until=720h
```

```bash
journalctl --vacuum-size=200M
```

الفيديو اللي بيتجهّز بياخد لحد 8 جيجا، وبتفضى لوحدها أول ما يخلص. ولو المساحة الفاضية أقل من حجم الفيديو + 24 جيجا، الفيديو مش
بيبدأ أصلًا وبيفضل «مستني» لحد ما تفضى مساحة، ومفيش حاجة بتضيع.

**تشوف إيه:** `host-check.sh` مابقاش يقول `disk`. لو `data/postgres` هو الكبير، كلّم اللي بيبني. **متمسحش أي حاجة جوه
`/srv/alshimy/data`**: دي البيانات نفسها.

## الإيميلات مبتوصلش

1. شوف [resend-status.com](https://resend-status.com/). لو واقعين، استنى: الرسايل بتتبعت لوحدها بعد ما يرجعوا.
2. افتح [resend.com](https://resend.com/) ← **Emails**. لو عدّيت 100 رسالة في اليوم أو 3000 في الشهر، دي الباقة المجانية.
3. لو مكتوب إن المفتاح غلط: [غيّر المفتاح](#تغير-مفتاح-سري) `EMAIL_API_KEY`.
4. لو مكتوب إن الدومين مش موثّق: اعمل عند Resend مفتاح Full access مؤقت، وشغّل ده، والصقه لما يطلبه، وامسحه من هناك بعدها:

   ```bash
   /srv/alshimy/releases/current/scripts/email-check.sh
   ```

اللي مجالوش الكود يطلب كود جديد. الرسالة اللي فشلت نهائي مبتتبعتش تاني.

## الملفات متعطلة

- `media-waiting`: ملف اترفع ومستني يتجهّز.
- `files-not-cleared`: درس اتمسح من أكتر من 30 يوم وملفه لسه موجود.

الاتنين شغل الجزء اللي اسمه `worker`. شغّله تاني وشوف قال إيه:

```bash
docker restart alshimy-worker-1 && sleep 60 && docker logs --since 2m alshimy-worker-1
```

لو فيه كلام عن `purge`: مفتاح `CLOUDFLARE_PURGE_TOKEN`. لو عن `storage`: مفاتيح `S3`. [غيّر المفتاح](#تغير-مفتاح-سري).

## فيديو مرفوع واقف

- `film-stuck`: فيديو واحد بيتجهّز بقاله أكتر من يوم. الطبيعي ساعة لساعة ونص لكل ساعة فيديو.
- `films-waiting`: فيه فيديوهات مستنية، ومفيش ولا واحد بدأ أو خلص من يوم. طابور طويل بيتحرك مش عطل، ومش هتجيلك عليه رسالة.

الموقع والدروس التانية شغالين عادي في الحالتين.

1. شوف المساحة. لو الفاضي أقل من 28 جيجا، ده السبب: [المساحة قربت تخلص](#المساحة-قربت-تخلص)، والفيديوهات هتكمل لوحدها.

   ```bash
   df -h /srv/alshimy
   ```

2. شوف وصل لإيه. كل سطر خطوة، وفيه اسم الخطوة وخدت قد إيه:

   ```bash
   docker logs --since 24h alshimy-worker-1 2>&1 | grep film_step | tail -n 20
   ```

3. شغّله تاني. الفيديو هيبدأ من الأول لوحده بعد دقايق:

   ```bash
   docker restart alshimy-worker-1
   ```

**تشوف إيه:** بعد 10 دقايق أمر الخطوة 2 بيطلع سطور جديدة. لو نفس الفيديو وقف تاني، شيله من الدرس من لوحة التحكم، والباقي
هيكمل. ابعت السطور للي بيبني: مفيهاش أسرار.

## الفيديوهات شغالة على الآيفون بس

`media-rules`: قاعدة في Cloudflare ناقصة أو اتغيرت. من غيرها الفيديو المرفوع مش بيشتغل على الأندرويد والكمبيوتر. الصوت ويوتيوب
شغالين عادي.

1. افتح لوحة Cloudflare: **R2 object storage** ← `alshimy-media` ← **Settings** ← **CORS Policy** ← **Edit**. الصق محتوى الملف
   ده كله واحفظ:

   ```bash
   cat /srv/alshimy/releases/current/r2/cors-public.json
   ```

2. في `alshimy.com` ← **Caching** ← **Configuration** ← **Purge Everything**. النسخ القديمة عند Cloudflare مفيهاش القاعدة.

**تشوف إيه:** بعد دقيقتين الأمر ده ميقولش `media-rules`:

```bash
/srv/alshimy/releases/current/scripts/host-check.sh
```

والفيديو بيشتغل على كمبيوتر. لو لسه، ابعت للي بيبني صورة من صفحة **CORS Policy**.

## الفيديو المرفوع مبيفتحش

`media-storage` وبعدها رقم: سألنا مخزن الملفات عن فيديو منشور ومطلعوش.

- **رقم بيبدأ بـ5** (زي `503`): العطل عند Cloudflare. افتح [صفحة حالتهم](https://www.cloudflarestatus.com) واستنى. بيرجع لوحده.
- **`404`**: ملفات الفيديو مش موجودة في المخزن.

**متعملش Purge للنسخ اللي عند Cloudflare**: ممكن تكون هي اللي لسه شغالة عند الناس.

لو `404`، أو العطل عدّى عليه ساعتين: ابعت للي بيبني الرسالة زي ما هي. ولحد ما يرد، الدروس اللي ليها فيديو على يوتيوب تقدر
ترجّعها ليه من صفحة الدرس.

**تشوف إيه:** الأمر ده ميقولش `media-storage`:

```bash
/srv/alshimy/releases/current/scripts/host-check.sh
```

## يوتيوب وقف

- `youtube-live`: بقاله نص ساعة مش عارف يشوف القناة فيها بث ولا لأ.
- `youtube-sync`: فيه سلسلة بقالها يوم كامل متقارنتش بالـplaylist بتاعتها.

**مفيش استعجال:** الموقع شغال، والدروس اللي عليه زي ما هي. لو الشيخ بيبث دلوقتي، شغّل البث بإيدك: لوحة التحكم ←
**البث والإعلانات** ← **تشغيل البث يدويًا**.

افتح لوحة التحكم ← **البث والإعلانات**، وشوف مكتوب إيه تحت «بث يوتيوب»:

| مكتوب إيه | تعمل إيه |
|---|---|
| «وصلنا للحد اليومي ليوتيوب» | استنى. الحد بيتجدد كل يوم الصبح، الساعة 9 أو 10. لو اتكرر يومين ورا بعض، ابعت للي بيبني |
| «يوتيوب رفض مفتاح الموقع» | [غيّر المفتاح](#تغير-مفتاح-سري) `YOUTUBE_API_KEY` |
| «يوتيوب مردش آخر مرة» | لو يوتيوب نفسه واقع، استنى. لو شغال عندك، شغّل الأمر اللي تحت |
| «آخر فحص» من أكتر من نص ساعة ومفيش سبب | شغّل الأمر اللي تحت |

```bash
docker restart alshimy-worker-1 && sleep 100 && docker logs --since 2m alshimy-worker-1
```

لو `youtube-sync` بس: افتح **السلاسل والدروس** ← السلسلة، والسبب مكتوب في مربع «يوتيوب». لو القائمة اتمسحت أو بقت خاصة على
يوتيوب، رجّعها عامة، أو اقفل المزامنة من نفس المربع عشان الرسالة تقف.

**تشوف إيه:** `host-check.sh` مابقاش يقول `youtube`.

## ساعة السيرفر غلط

```bash
systemctl restart systemd-timesyncd && sleep 10 && timedatectl
```

**تشوف إيه:** `System clock synchronized: yes`.

## تغير إعداد

مثال: تفتح الموقع لجوجل. افتح الملف، غيّر القيمة، احفظ (Ctrl+O وEnter، وبعدين Ctrl+X):

```bash
nano /srv/alshimy/env/app.env
```

| السطر | معناه |
|---|---|
| `SITE_LISTED=yes` | جوجل يشوف الموقع. `no` يخفيه |
| `HSTS_MAX_AGE=31536000` | المتصفح ميفتحش الموقع غير بـ HTTPS لمدة سنة. **بعد أسبوع من الافتتاح بس**، لأن الرجوع فيها صعب |

وبعدين:

```bash
/srv/alshimy/releases/current/scripts/release.sh restart
```

**تشوف إيه:** `is live`. لو كتبت حاجة غلط، هو بيرجّع الملف القديم لوحده، ويسيب بتاعك جنبه باسم آخره `.rejected`.

## تغير مفتاح سري

**أي مفتاح من شركة** (R2 أو Resend أو Turnstile أو Cloudflare أو يوتيوب):

1. اعمل المفتاح الجديد عند الشركة. متمسحش القديم دلوقتي.
2. اكتبه مكان القديم، بين علامتين `'`. مفاتيح النسخ والتنبيهات في `backup.env`، والباقي في `providers.env`:

   ```bash
   nano /srv/alshimy/env/providers.env
   ```

3. شغّل:

   ```bash
   /srv/alshimy/releases/current/scripts/release.sh restart
   ```

4. لما تشوف `is live`، امسح القديم عند الشركة.

**مفتاح يوتيوب** نفس الخطوات، والسطر اسمه `YOUTUBE_API_KEY`. تعمله من
[console.cloud.google.com](https://console.cloud.google.com/apis/credentials) بإيميل المشروع ← **Create credentials** ←
**API key**، وقبل ما تنسخه حدّد له حاجتين: **YouTube Data API v3** بس، وعنوان السيرفر بس (**IP addresses**). لو سبت السطر
فاضي الموقع بيشتغل عادي، بس الاستيراد والمزامنة واكتشاف البث بيقفوا.

**باسورد قاعدة البيانات.** السطور دي بالترتيب، ومن غير ما تقفل الشاشة بينهم:

```bash
cd /srv/alshimy/env && old="$(sed -n "s/^POSTGRES_PASSWORD=//p" generated.env | tr -d "'")" && new="$(openssl rand -hex 32)"
```

```bash
printf "ALTER ROLE alshimy PASSWORD '%s';" "$new" | docker exec -i alshimy-postgres-1 psql -U alshimy -q
```

```bash
sed -i -f /dev/stdin generated.env <<<"s|$old|$new|g"
```

```bash
/srv/alshimy/releases/current/scripts/release.sh restart; unset old new
```

**باسورد Redis.** نفس الفكرة، سطرين:

```bash
cd /srv/alshimy/env && sed -i -f /dev/stdin generated.env <<<"s|^REDIS_PASSWORD=.*|REDIS_PASSWORD=$(openssl rand -hex 32)|"
```

```bash
/srv/alshimy/releases/current/scripts/release.sh restart
```

**مفاتيح الموقع نفسه** (في `generated.env`): كل واحد بيتغيّر بنفس طريقة سطر Redis، بالاسم بتاعه.

| المفتاح | اللي هيحصل |
|---|---|
| `SESSION_CSRF_KEY` أو `ANONYMOUS_COOKIE_SIGNING_KEY` أو `ANONYMOUS_CSRF_KEY` | كل الناس هتسجّل دخول من جديد |
| `IDENTITY_OTP_PEPPER` | الأكواد اللي اتبعتت خلاص مش هتشتغل. يطلبوا كود جديد |
| `OUTBOX_PROTECTED_PAYLOAD_KEY` | ده طوله لازم 32 حرف، فاستعمل `openssl rand -hex 16`، وغيّر `OUTBOX_PROTECTED_PAYLOAD_KEY_VERSION` كمان من `v1` لـ `v2`. الإيميلات المستنية هتضيع |

## مفتاح ضاع

| ضاع إيه | تعمل إيه |
|---|---|
| مفتاح دخولك للسيرفر، والجهاز لسه معاك | من موقع شركة السيرفر افتح الـ Console، واكتب المفتاح العام الجديد في `/home/<اسمك>/.ssh/authorized_keys` |
| اللابتوب اتسرق | نفس اللي فوق **وامسح السطر القديم**، وبعدين غيّر [كل المفاتيح](#تغير-مفتاح-سري) اللي كانت محفوظة عليه |
| مفتاح النشر بتاع GitHub اتسرّب | اللي معاه يقدر بس ينقل الموقع بين نسخ إنت وافقت عليها قبل كده. اعمل مفتاح جديد وشغّل الأمر اللي تحت، وبعدين غيّر `DEPLOY_SSH_KEY` عند GitHub |
| مفتاح النسخ (`backup.key`)، والسيرفر شغال | انسخه تاني من `/srv/alshimy/env/backup.key` لبرنامج الباسوردات |
| مفتاح النسخ اتسرّب | اعمل واحد جديد (تحت)، و**احتفظ بالقديم 56 يوم**: النسخ القديمة مبتتفتحش غير بيه |
| مفتاح النسخ ضاع **والسيرفر ضاع** | النسخ مش هتتفتح. عشان كده هو في برنامج الباسوردات |
| باسورد مدير | «نسيت كلمة السر» في صفحة الدخول. ومن الإعدادات: «خروج من كل الأجهزة» |

مفتاح نشر جديد. على جهازك:

```bash
ssh-keygen -t ed25519 -N '' -C '' -f alshimy-deploy
```

على السيرفر، بمحتوى `alshimy-deploy.pub`:

```bash
/srv/alshimy/releases/current/scripts/server-setup.sh --admin <اسمك> --deploy-key 'ssh-ed25519 …'
```

مفتاح نسخ جديد:

```bash
cd /srv/alshimy/env && mv backup.key backup-old.key && age-keygen -o backup.key && nano backup.env
```

السطر اللي بيبدأ بـ `age1` اللي طلع على الشاشة يتحط في `BACKUP_AGE_RECIPIENT`. انقل `backup.key` كله لبرنامج الباسوردات، وبعدين
شغّل `backup.sh`.

## شهادة قربت تنتهي

| الاسم في الرسالة | هي إيه | تعمل إيه |
|---|---|---|
| `origin` | شهادة الموقع من Cloudflare | **أ** |
| `cloudflare` | اللي Cloudflare بيثبت بيها إنه هو | **ب** |
| `release-check` | اللي السيرفر بيختبر بيها النشر | **ج** |
| `redis` | بين أجزاء الموقع | **د** |
| `edge-ca` | اللي مضت على `cloudflare` و`release-check` | **هـ** |
| `redis-ca` | اللي مضت على `redis` | **و** |

كل أمر من دول بيشيل القديم على جنب، ويعمل الجديد. لو حصل غلط، القديم في `/srv/alshimy/tls/old`.

**أ. `origin`.** اعرض الطلب وانسخه:

```bash
cat /srv/alshimy/tls/origin.csr
```

في Cloudflare ← **SSL/TLS** ← **Origin Server** ← **Create Certificate** ← **Use my private key and CSR**. الصق الطلب، واختار
15 سنة، وانسخ الشهادة. الصقها هنا، وبعدها Enter وCtrl+D:

```bash
cat > /srv/alshimy/tls/origin.crt
```

```bash
docker restart alshimy-caddy-1
```

**ب. `cloudflare`.**

```bash
cd /srv/alshimy/tls && mkdir -p old && mv cloudflare.* old/ && /srv/alshimy/releases/current/scripts/make-secrets.sh && cat cloudflare.crt cloudflare.key
```

في Cloudflare ← **SSL/TLS** ← **Origin Server** ← **Authenticated Origin Pulls** ارفع الاتنين. الموقع مبيقفش: القديمة شغالة لحد ما
الجديدة تتفعّل. بعد ما تخلص اقفل الشاشة، لأن المفتاح ظاهر عليها.

**ج. `release-check`.**

```bash
cd /srv/alshimy/tls && mkdir -p old && mv release-check.* old/ && /srv/alshimy/releases/current/scripts/make-secrets.sh
```

**د. `redis`.** الموقع هيقف كام ثانية:

```bash
cd /srv/alshimy/tls && mkdir -p old && mv redis.* old/ && /srv/alshimy/releases/current/scripts/make-secrets.sh && docker restart alshimy-redis-1
```

**هـ. `edge-ca`.** الموقع هيقف لحد ما ترفع الشهادة الجديدة عند Cloudflare، فاعملها بالليل:

```bash
cd /srv/alshimy/tls && mkdir -p old && mv edge-ca.* cloudflare.* release-check.* old/ && /srv/alshimy/releases/current/scripts/make-secrets.sh && docker restart alshimy-caddy-1 && cat cloudflare.crt cloudflare.key
```

وبعدها على طول ارفعها زي **ب**.

**و. `redis-ca`.** الموقع هيقف كام ثانية:

```bash
cd /srv/alshimy/tls && mkdir -p old && mv redis-ca.* redis.* old/ && /srv/alshimy/releases/current/scripts/make-secrets.sh && docker restart alshimy-redis-1 alshimy-api-1 alshimy-worker-1
```

**تشوف إيه بعد أي واحدة:** `release.sh restart` بيخلص بـ `is live`، و`host-check.sh` مابقاش يقول `certificate`. الموقع بيفتح من
الموبايل.

**التواريخ** (بنكتبها يوم التشغيل، T065):

| الشهادة | بتنتهي يوم |
|---|---|
| `origin` | لسه |
| `cloudflare` | لسه |
| الباقي | لسه |

## موقع تاني على نفس السيرفر

السيرفر يقدر يشيل موقع تاني صغير، بس الموقع ده هو صاحب البورت 443، فالتاني لازم يعدّي من خلاله. دي مش شغلانة بالليل، وكلّم
اللي بيبني. اللي لازم يعرفه:

- التاني يبقى مشروع Compose لوحده، باسمه وفولدره (`/srv/<اسم الموقع>`)، وبقاعدة بيانات وباسوردات لوحده، وبشبكة لوحده.
- مفيش جزء منه يفتح بورت على النت، ولا يشوف `/srv/alshimy`.
- عنوانه يتزاد في `deploy/caddy/Caddyfile` هنا، ويتنشر زي أي نسخة، وcaddy يدخل شبكته.
- قبلها شوف المساحة والذاكرة: `free -h` و`df -h`. الأجزاء اللي هنا واخدة لحد 5.5 جيجا من الـ 8.
- النسخ الاحتياطية بتاعته لوحده. اللي هنا مبتاخدش غير قاعدة بيانات alshimy.

</div>
