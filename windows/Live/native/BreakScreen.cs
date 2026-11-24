using System;
using System.Drawing;
using System.Diagnostics;
using System.IO;
using System.Net.Mail;
using System.Threading;
using System.Windows.Forms;

namespace Conmi.ScreenTime {
 internal static class BreakScreen {
    static volatile bool visible;

    internal static void Show(Func<bool> stillDue, Action release, string folder, string caseId, long periodEnd) {
        if (visible) return;
        visible = true;
        var thread = new Thread(delegate() {
            try { using (var window = Create(stillDue, release, folder, caseId, periodEnd)) Application.Run(window); }
            catch (Exception ex) { Console.Error.WriteLine(ex.Message); }
            finally { visible = false; }
        });
        thread.IsBackground = true;
        thread.SetApartmentState(ApartmentState.STA);
        thread.Start();
    }

    static Form Create(Func<bool> due, Action release, string folder, string caseId, long periodEnd) {
        var form = new Form { Text="Conmi", TopMost=true, StartPosition=FormStartPosition.Manual,
            FormBorderStyle=FormBorderStyle.None, Bounds=SystemInformation.VirtualScreen,
            BackColor=Color.AliceBlue, ForeColor=Color.MidnightBlue, AutoScaleMode=AutoScaleMode.Dpi };
        var panel = new FlowLayoutPanel { FlowDirection=FlowDirection.TopDown, WrapContents=false,
            AutoSize=true, Padding=new Padding(20) };
        // Put the actions on the primary monitor even on asymmetric multi-monitor layouts.
        var bounds = Screen.PrimaryScreen.WorkingArea;
        panel.Location = new Point(bounds.Left-form.Left+Math.Max(0,(bounds.Width-440)/2),
            bounds.Top-form.Top+Math.Max(0,(bounds.Height-380)/2));
        form.Controls.Add(panel);
        panel.Controls.Add(new Label { Text="Время на сегодня закончилось", Font=new Font("Segoe UI",19), AutoSize=true });
        panel.Controls.Add(new Label { Text="Новый лимит начнётся в полночь.", AutoSize=true });
        panel.Controls.Add(new Label { Text="Номер обращения", AutoSize=true });
        var reference = new TextBox { Width=400, ReadOnly=true, Text=caseId, AccessibleName="Номер обращения" };
        panel.Controls.Add(reference);
        var copy = new Button { Text="Скопировать номер", AutoSize=true };
        panel.Controls.Add(copy);
        var draft = new TextBox { Width=400, Height=82, Multiline=true, MaxLength=3000, AccessibleName="Сообщение в поддержку" };
        var file = Path.Combine(folder,"support-draft.txt");
        if (File.Exists(file)) draft.Text=File.ReadAllText(file);
        panel.Controls.Add(draft);
        var status = new Label { Width=410, Height=42 };
        copy.Click += delegate { try { Clipboard.SetText(reference.Text); status.Text="Номер скопирован."; }
            catch { reference.Focus(); reference.SelectAll(); status.Text="Нажмите Ctrl+C, чтобы скопировать номер."; } };
        var save = new Button { Text="Сохранить черновик", AutoSize=true };
        save.Click += delegate { try { File.WriteAllText(file,draft.Text); status.Text="Черновик сохранён на этом компьютере."; }
            catch(Exception ex){status.Text=ex.Message;} };
        panel.Controls.Add(save);
        var contact = Path.Combine(AppDomain.CurrentDomain.BaseDirectory,"support-email.txt");
        if (File.Exists(contact)) {
            MailAddress address;
            try { address=new MailAddress(File.ReadAllText(contact).Trim()); } catch { address=null; }
            if(address!=null){
                var mail=new Button { Text="Открыть письмо в поддержку", AutoSize=true };
                mail.Click+=delegate { try { File.WriteAllText(file,draft.Text); form.TopMost=false;
                    Process.Start(new ProcessStartInfo("mailto:"+Uri.EscapeDataString(address.Address)+"?subject=Conmi%20"+caseId+"&body="+Uri.EscapeDataString(draft.Text)){UseShellExecute=true});
                }catch(Exception ex){form.TopMost=true;status.Text=ex.Message;} };
                panel.Controls.Add(mail);
            }
        } else status.Text="Адрес поддержки пока не настроен. Можно сохранить черновик.";
        var support = new Button { Text="Написать в поддержку Conmi", AutoSize=true };
        support.Click += async delegate {
            support.Enabled=false;
            try {
                var ticket=await System.Threading.Tasks.Task.Run(()=>SupportCase.Open(folder,caseId,periodEnd));
                if(form.IsDisposed)return;
                reference.Text=ticket.id+"."+ticket.reader;
                reference.SelectAll();
                try { Clipboard.SetText(reference.Text); } catch { reference.Focus(); }
                status.Text="Вставьте ключ со строки выше на сайте. Запрос рассмотрит оператор.";
                form.TopMost=false;
                Process.Start(new ProcessStartInfo(SupportCase.Site+"/ticket/open"){UseShellExecute=true});
            }catch(Exception ex){if(!form.IsDisposed)status.Text=ex.Message;}
            finally{if(!form.IsDisposed)support.Enabled=true;}
        };
        panel.Controls.Add(support);
        panel.Controls.Add(status);
        status.Text="Для связи с оператором нажмите «Написать в поддержку Conmi».";
        var exit = new Button { Text="Аварийный выход до завтра", AutoSize=true };
        exit.Click += delegate { form.Close(); };
        panel.Controls.Add(exit);
        var timer = new System.Windows.Forms.Timer { Interval=1000 };
        timer.Tick += delegate { if (!due()) form.Close(); };
        form.FormClosing += delegate { timer.Dispose(); if(due()) release(); };
        form.Shown += delegate { timer.Start(); form.Activate(); };
        return form;
    }
 }
}
