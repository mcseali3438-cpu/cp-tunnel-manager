# cp-tunnel-manager

ابزار تعاملی برای راه‌اندازی تانل **split** روی پنل‌های سنایی (3x-ui v3):
**آپلود از سرور ایران، دانلود مستقیم از سرور خارج** — بدون اینکه کاربر نهایی چیزی تنظیم کند.

> پنل سنایی دکمه‌ای برای split ندارد. این ابزار آن را از راه درست انجام می‌دهد:
> `downloadSettings` را داخل `xhttpSettings` می‌گذارد و `share_addr` را به ریله ست می‌کند،
> بعد پنل خودش موقع ساخت لینک ساب، split را داخل `extra` لینک می‌گذارد.

- هیچ IP، دامنه یا رمزی در کد نیست — همه‌چیز از `inventory.json`
- گواهی SSL خودکار (Let's Encrypt) یا حالت **Reality** بدون گواهی و مقاوم به فیلترینگ
- پروب و فیکس خودکار MTU مسیر
- تأیید نهایی: هر دو لگ باید جداگانه جواب دهند

---

## چرا split؟

در بعضی مسیرها (مثل ایران → آلمان) مسیر آپلود کند یا نیمه‌باز است، ولی دانلود مستقیم سرعت خوبی دارد. با split:

```
گوشی ──آپلود──▶ سرور ایران ──L4 tunnel──▶ سرور خارج ──▶ اینترنت
گوشی ◀──دانلود────── مستقیم از سرور خارج ◀──
```

یعنی پهنای باند دانلود از گلوگاه سرور ایران رد نمی‌شود.

---

## پیش‌نیازها

| مورد | توضیح |
|---|---|
| یک سرور ایران | با پنل سنایی نصب‌شده (پنل روی هر پورتی باشد مهم نیست) |
| یک یا چند سرور خارج | هر کدام با پنل سنایی مستقل |
| دامنه | با امکان ساخت رکورد A برای زیردامنه‌ها (مثلاً `de1.example.com`) |
| `go` | برای بیلد — اسکریپت نصب خودش نصب می‌کند |
| `sshpass` | فقط اگر ورود SSH با رمز است: `apt-get install -y sshpass` |

ابزار را **روی سرور ایران** اجرا کن (باید هم به پنل ایران و هم به پنل خارج دسترسی داشته باشد).

---

## مرحله ۱ — انتقال و نصب

```bash
# پروژه را روی سرور ایران بگذار
cd /root/cpm
bash install.sh
```

اسکریپت `install.sh` این کارها را می‌کند:

1. دنبال `go` می‌گردد و اگر نبود نصب می‌کند
2. پروژه را بیلد می‌کند
3. باینری را در `/usr/local/bin/cpm` نصب می‌کند

بعد از نصب:

```bash
cpm
```

اگر منو باز شد، نصب درست است.

---

## مرحله ۲ — ساخت فایل تنظیمات

```bash
cpm init
cp inventory.example.json inventory.json
chmod 600 inventory.json      # رمزها داخلش است
nano inventory.json
```

### ساختار `inventory.json`

```json
{
  "domain": "example.com",

  "dns": {
    "provider": "cloudflare",
    "token": "CLOUDFLARE_API_TOKEN",
    "zone_hint": "example.com"
  },

  "relays": [
    {
      "name": "iran1",
      "host": "IR_SERVER_IP",
      "ssh_user": "root",
      "ssh_pass": "IR_SSH_PASSWORD",
      "panel_url": "https://IR_SERVER_IP:809/PANEL_SECRET_PATH/",
      "panel_user": "IR_PANEL_USER",
      "panel_pass": "IR_PANEL_PASS",
      "port_start": 5040,
      "port_end": 5060
    }
  ],

  "exits": [
    {
      "name": "de1",
      "host": "EX_SERVER_IP",
      "ssh_user": "root",
      "ssh_pass": "EX_SSH_PASSWORD",
      "panel_url": "https://EX_SERVER_IP:5070/PANEL_SECRET_PATH/",
      "panel_user": "EX_PANEL_USER",
      "panel_pass": "EX_PANEL_PASS",
      "sub_domain": "de1",
      "port": 5040,
      "security": "tls"
    }
  ]
}
```

### توضیح فیلدها

| فیلد | معنی |
|---|---|
| `domain` | دامنه اصلی که زیردامنه‌ها زیرش ساخته می‌شوند |
| `dns.provider` | `cloudflare` خودکار / `manual` فقط دستور چاپ می‌کند / `none` رکورد از قبل هست |
| `relays[].port_start/port_end` | بازه پورتی که برای هر خروجی یک پورت آزاد از آن گرفته می‌شود |
| `exits[].sub_domain` | پیشوند دامنه؛ `de1` یعنی `de1.example.com` — همین می‌شود SNI و گواهی |
| `exits[].port` | پورت اینباند روی سرور خارج (همان پورت لگ دانلود) |
| `exits[].security` | `tls` یا `reality` |

### حالت Reality (مقاوم‌ترین به فیلترینگ)

```json
{
  "name": "de1",
  "security": "reality",
  "reality": { "dest": "example.com:443", "short_id": "ab12cd34" }
}
```

در این حالت گواهی لازم نیست و کلیدها خودکار ساخته می‌شوند. `dest` سایتی است که هندشیک شبیه آن دیده می‌شود.

---

## مرحله ۳ — بررسی قبل از تغییر (فقط‌خواندنی)

```bash
cpm doctor
```

نمونه خروجی واقعی:

```
ریله 10.0.0.1: login OK، 5 اینباند
   id=6 port=5040 tunnel "cp-tunnel-pipe"
خروجی 10.0.0.2: login OK، 6 اینباند
   id=58 port=5040 vless "cp-tunnel-exit"
✓ DNS dash.example.com
✓ دانلود مستقیم (TLS)
✓ آپلود از ریله
✓ SPLIT فعال (هر دو لگ)
```

اگر هر خط `✗` داشت، همان‌جا را درست کن — معمولاً: مسیر پنل، رمز، DNS یا پورت 80 برای گواهی.

---

## مرحله ۴ — اجرا

```bash
cpm add de1
```

این هفت مرحله انجام می‌شود:

| # | مرحله | جزئیات |
|---|---|---|
| ۱ | DNS | رکورد A برای `de1.example.com` → IP خروجی |
| ۲ | گواهی SSL | certbot standalone (فقط حالت tls) |
| ۳ | پورت ریله | اولین پورت آزاد از بازه |
| ۴ | اینباند خروجی | vless + xhttp + downloadSettings + share_addr |
| ۵ | اینباند ریله | tunnel: پورت ریله → خروجی:پورت |
| ۶ | پروب MTU | بهترین MSS مسیر + فیکس دائمی در `rc.local` |
| ۷ | تأیید | هر دو لگ TLS باید جواب دهند |

---

## مرحله ۵ — دادن کانفیگ به کاربران

بعد از اجرای موفق، در پنل **سرور خارج** به اینباند `cp-tunnel-exit` (یا هر نامی که ابزار ساخته) برو
و برای مشتری‌ها `client` اضافه کن — همان‌طور که همیشه کار می‌کردی.

لینک ساب خودِ پنل، split را کامل می‌دهد:

```
vless://UUID@RELAY_IP:RELAY_PORT?type=xhttp&sni=de1.example.com
  &extra={"downloadSettings":{"address":"de1.example.com","port":5040,...}}
```

**کاربر فقط ساب را آپدیت می‌کند — هیچ تنظیم دستی لازم نیست.**

---

## دستورها

| دستور | کار |
|---|---|
| `cpm` | منوی تعاملی |
| `cpm init` | ساخت نمونه inventory |
| `cpm doctor` | بررسی فقط‌خواندنی همه اجزا |
| `cpm add <name>` | پیاده‌سازی کامل یک خروجی |
| `cpm verify` | تأیید دو لگ و split |
| `cpm mtu` | پروب/فیکس دوباره MSS |
| `cpm exits` | وضعیت خروجی‌های deploy‌شده |

---

## افزودن خروجی جدید

فقط یک عضو به `exits` اضافه کن و:

```bash
cpm add fi1
```

پورت آزاد بعدی روی ریله خودکار گرفته می‌شود و هیچ کانفیگ موجودی تغییر نمی‌کند.

---

## عیب‌یابی

| نشانه | علت | راه‌حل |
|---|---|---|
| `login rejected` | مسیر مخفی پنل یا رمز | `panel_url` باید مسیر کامل داشته باشد و `/` آخر |
| گواهی صادر نمی‌شود | پورت 80 بسته یا DNS هنوز انتشار نشده | فایروال را باز کن، DNS را چک کن |
| آپلود کار می‌کند ولی دانلود نه | SNI بلاک شده یا MTU | `cpm mtu`؛ SNI را به دامنه خودت نگه دار |
| هر دو لگ `✗` | اینباند ریله/خروجی بالا نیست | `systemctl status x-ui` روی هر دو سرور |
| اتصال وصل می‌شود ولی بدون ترافیک | MSS مسیر خیلی بزرگ | `cpm mtu` |

### نکات مهم

- `share_addr` **نباید پورت داشته باشد** — پنل پورت اینباند را خودش به لینک می‌گذارد.
- اگر روی ریله `net.ipv4.tcp_mtu_probing=1` باشد، هر کانکشن جدید کند می‌شود؛ برای مسیرهای
  سیاه‌چاله MTU، clamp دستی بهتر است.
- در دبیان/اوبونتو فایل‌های `sysctl.d` با ترتیب حروف الفبا لود می‌شوند؛ فایل شما باید بعد از بقیه باشد.

---

## ساختار کد

```
cmd/cpm/main.go        CLI و منوی تعاملی
internal/model         inventory + state
internal/sshx          اجرای دستور و آپلود فایل روی سرورها
internal/panel         کلاینت API سنایی (csrf/login/inbound)
internal/dns           رکورد A خودکار
internal/cert          گواهی Let's Encrypt
internal/exit          اینباند خروجی + downloadSettings + کلید Reality
internal/relay         تخصیص پورت + اینباند tunnel
internal/mtu           پروب MSS + فیکس دائمی
internal/verify        تأیید دو لگ و split
```

هر ماژول مستقل است؛ افزودن قابلیت جدید یعنی یک پکیج جدید، بدون دست زدن به بقیه.

---

## امنیت

- `inventory.json` و `cpm-state.json` در `.gitignore` هستند — هرگز کامیت نکن.
- `chmod 600 inventory.json` روی سرور.
- ترجیحاً برای SSH کلید بگذار: فیلد `ssh_key` به جای `ssh_pass`.
- توکن Cloudflare و رمزها را در صورت لو رفتن عوض کن.

---

## لایسنس

MIT
