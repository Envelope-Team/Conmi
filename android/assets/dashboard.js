const icons={bell:'M4 17h16l-2-3V9a6 6 0 0 0-12 0v5z M10 20q2 3 4 0',sliders:'M2 6h7m5 0h8M2 17h12m5 0h3 M9 6a2.5 2.5 0 1 0 5 0a2.5 2.5 0 1 0-5 0 M14 17a2.5 2.5 0 1 0 5 0a2.5 2.5 0 1 0-5 0',chat:'M6 18l-3 3v-6Q0 3 9 3h6q7 0 7 7t-7 8z M8 10h.1m4 0h.1m4 0h.1',person:'M8 7a4 4 0 1 0 8 0a4 4 0 1 0-8 0 M3 21q0-7 9-7t9 7z',home:'M2 11l10-9 10 9 M5 10v11h5v-7h4v7h5V10',tasks:'M4 3h16v18H4z M7 12l3 3 6-7',settings:'M9 3h6l1 3 3 1 2 4-2 2v4l-4 3-3-1-3 1-4-3v-4l-2-2 2-4 3-1z M9 12a3 3 0 1 0 6 0a3 3 0 1 0-6 0'};
function icon(node,key){node.innerHTML='<svg class="icon" aria-hidden="true" viewBox="0 0 24 24"><path d="'+icons[key]+'"/></svg>'}

const el=id=>document.getElementById(id);
document.querySelectorAll('[data-icon]').forEach(n=>icon(n,n.dataset.icon));
const host=el('host'), nav=document.querySelector('nav');
let state={}, screen='home', selected='', preview=false, usage={};
function node(tag,text,cls){
    const n=document.createElement(tag);
    if(text!=null)n.textContent=text;
    if(cls)n.className=cls;
    return n;
}
function button(text,fn,cls){
    const b=node('button',text,cls);b.onclick=fn;return b;
}
function duration(n){return n%60===0&&n>=60?(n/60)+' '+translate('ч'):n+' '+translate('мин')}
function date(ms){return new Date(ms).toLocaleDateString(language,{day:'numeric',month:'long'})}
function render(s){
    if(state.role!==s.role){screen='home';selected='';preview=false}
    state=s;
    const owner=s.role==='host';
    document.body.className=s.theme||'ice';
    const title=document.querySelector('header h1');
    const profile=owner&&screen==='profile'?(preview?demoData().members:s.members).find(m=>m.id===selected):null;
    title.querySelector('.brandName').textContent=profile?profile.name:'Conmi';
    title.querySelector('.heart').hidden=!!profile;
    el('participant').hidden=s.role!=='participant'||screen==='join';
    host.hidden=!owner&&screen!=='join';
    nav.hidden=!s.role;
    el('chatNav').setAttribute('aria-current',screen==='join'?'page':'false');
    nav.querySelector('[data-action="home"]').setAttribute('aria-current',screen==='join'?'false':'page');
    el('back').hidden=screen==='home'&&!preview;
    if(owner){drawHost();return}
    if(screen==='join'){drawJoin();return}
    if(!s.role)return;
    const active=!!s.until;
    el('sourceTitle').textContent=active?translate('Ограничения уже получены'):translate('Настроить свои ограничения');
    el('hint').textContent=active?translate('Настроены управляющим'):translate('Выберите время и правила');
    el('sourceAction').textContent=active?translate('✓ Активны'):translate('Настроить →');
    el('sourceAction').onclick=()=>Phone.open(active?'notifications':'limits');
    el('access').hidden=s.service&&s.usageAllowed;
    el('expiry').textContent=active?'Правила действуют до '+date(s.until):'';
    drawRules();
}
function drawRules(){
    const root=el('rules');root.replaceChildren();
    for(const [name,value,key,limit] of state.rows||[]){
        const row=node('div',null,'row'), line=node('div',null,'spread');
        const used=usage[key];
        line.append(node('span',key && key!=='@group'?name:translate(name)),node('small',key&&used!=null?used+' '+translate('из')+' '+limit+' '+translate('мин'):value));
        row.append(line);
        if(key&&used!=null){
            const p=node('progress');p.max=limit;p.value=Math.min(used,limit);p.setAttribute('aria-label',name);
            const labels=node('div',null,'spread');
            labels.append(node('small',translate('Использовано')+' '+used+' '+translate('мин')),node('small',translate('Осталось')+' '+Math.max(0,limit-used)+' '+translate('мин')));
            row.append(p,labels);
        }
        root.append(row);
    }
    if(!root.children.length)root.append(node('small',translate('Дополнительных ограничений нет')));
}
function clock(left,total,enabled,apps){
    if(state.role!=='participant')return;
    const min=Math.ceil(left/60);
    el('remaining').textContent=!enabled?'∞':left<0?'—':Math.floor(min/60)+':'+String(min%60).padStart(2,'0');
    el('daily').textContent=!enabled?translate('Без лимита'):left<0?translate('Нужен доступ'):translate('из')+' '+duration(total);
    el('arc').style.strokeDashoffset=270.18*(1-(enabled&&left>=0&&total?Math.min(1,left/(60*total)):0));
    usage=apps||{};drawRules();
}
function go(page,id){
    screen=page;selected=id||'';render(state);window.scrollTo(0,0);
}
function back(){
    if(screen==='home'&&!preview)return false;
    if(screen==='home')preview=false;
    if(['edit','release','demoChat'].includes(screen))go('profile',selected);
    else go('home');
    return true;
}
el('back').onclick=back;
document.querySelector('[data-action="home"]').onclick=()=>{preview=false;go('home')};
document.querySelectorAll('[data-action="settings"]').forEach(b=>b.onclick=()=>Phone.open('settings'));
el('chatNav').onclick=()=>{
    Phone.open('chat');
};
function demoData(){
    const raw=localStorage.getItem('conmi.dashboard.preview.v1');
    if(raw){try{return JSON.parse(raw)}catch(e){}}
    const demo={members:[{id:'ash',name:'Ashley',minutes:120,until:Date.now()+7*86400000,
        rows:[['Весь телефон','120 мин/день'],['Время сна','23:00–07:00'],['Discord','30 мин/день'],['Blur Media','Средний']]}],
        requests:[{id:'mika',name:'Mika',minutes:90},{id:'sasha',name:'Sasha',minutes:180}]};
    saveDemo(demo);return demo;
}
function saveDemo(d){localStorage.setItem('conmi.dashboard.preview.v1',JSON.stringify(d))}
function intro(title,detail){
    const card=node('article');card.append(node('h2',title),node('small',detail));host.append(card);return card;
}
function memberButton(m,subtitle,fn){
    const b=button('',fn,'person'), words=node('span',null,'text');
    words.append(node('strong',m.name),node('small',subtitle));
    b.append(node('span',Array.from(m.name)[0]||'•','avatar'),words,node('span','›'));
    return b;
}
function quick(title,subtitle,fn){
    const b=button('',fn,'quick'), mark=node('i');
    icon(mark,title===translate('Заявки')?'chat':'tasks');
    b.append(mark,node('strong',title),node('small',subtitle));return b;
}
function drawHost(){
    host.replaceChildren();
    const demo=demoData();
    const members=preview?demo.members:state.members.filter(m=>m.accepted);
    const pending=preview?demo.requests:state.members.filter(m=>!m.accepted);
    if(preview)host.append(node('small',translate('Деморежим · данные только на этом телефоне'),'demo'));
    if(screen==='home'){
        const card=node('article'), top=node('div',null,'spread');
        top.append(node('span',translate('Ваши участники')),node('strong',members.length+' / 10'));
        const count=node('p');count.append(node('strong',members.length,'count'),node('small',' '+translate('подключены')));
        const bar=node('progress');bar.max=10;bar.value=members.length;bar.setAttribute('aria-label','Подключены');
        card.append(top,count,bar);host.append(card);
        const pair=node('div',null,'pair');
        pair.append(quick(translate('Заявки'),preview?pending.length+' ожидают':'Приглашения и заявки',()=>go('requests')),
            quick(translate('Код набора'),preview?'DEMO-CONMI':'Пригласить участника',()=>go('code')));
        host.append(pair,node('h2',translate('Мои участники')));
        for(const m of members)host.append(memberButton(m,m.rows?.length?translate('Ограничения активны'):translate('Открыть профиль'),()=>{
            go('profile',m.id);if(!preview)Phone.member(m.id,'profile');
        }));
        if(!members.length){
            const card=intro(translate('Пока нет участников'),translate('Когда человек примет приглашение, здесь появится его профиль.'));
            card.classList.add('empty');
            const add=button(translate('Создать приглашение'),()=>preview?go('code'):Phone.open('invite'),'primary');
            add.disabled=!preview && state.members.length>=10;card.append(add);
        }
        return;
    }
    if(screen==='requests'){
        if(preview){
            intro(translate('Заявки'),pending.length?'Выберите участника, чтобы принять его условия.':'Новых заявок нет.');
            for(const m of pending)host.append(memberButton(m,'Весь телефон · '+m.minutes+' мин/день',()=>go('request',m.id)));
        }else{
            intro(translate('Открытые приглашения'),pending.length?translate('Участники могут принять приглашение по коду.'):translate('Открытых приглашений пока нет.'));
            for(const m of pending)host.append(memberButton(m,'Ожидает принятия · посмотреть код',()=>Phone.member(m.id,'chat')));
            host.append(button(translate('Попробовать демо входящих заявок'),()=>{preview=true;go('requests')}));
        }
        return;
    }
    if(screen==='code'){
        if(preview){intro('DEMO-CONMI','Тестовый код для заявки на этом телефоне.');return}
        intro(translate('Код набора'),'У каждого приглашения свой код. Сначала выберите условия, затем поделитесь кодом с участником.');
        const b=button(translate('Создать приглашение'),()=>Phone.open('invite'),'primary');b.disabled=state.members.length>=10;
        host.append(b);if(b.disabled)host.append(node('p','Все места заняты участниками и приглашениями.','note'));
        return;
    }
    if(screen==='request'){
        const m=pending.find(x=>x.id===selected);if(!m){go('requests');return}
        intro('Заявка · '+m.name,'Предлагает дневной лимит телефона '+m.minutes+' минут.');
        const b=button(translate('Принять участника'),()=>{
            if(demo.members.length>=10)return;
            demo.requests=demo.requests.filter(x=>x.id!==m.id);
            m.rows=[['Весь телефон',m.minutes+' мин/день']];demo.members.push(m);saveDemo(demo);go('home');
        },'primary');b.disabled=members.length>=10;host.append(b,button(translate('Оставить на потом'),()=>go('requests')));return;
    }
    const m=members.find(x=>x.id===selected);if(!m){go('home');return}
    if(screen==='profile'){
        const hero=node('div',null,'hero');hero.append(node('span',Array.from(m.name)[0],'avatar'),node('h2',m.name),
            node('small',m.rows?.length?translate('Ограничения активны'):preview||m.known?translate('Без активных ограничений'):translate('Сведения пока не получены')));host.append(hero);
        const card=node('article');card.append(node('h2',translate('Текущие ограничения')));
        for(const [name,value] of m.rows||[]){
            const row=node('div',null,'spread row');row.append(node('span',translate(name)),node('small',value));card.append(row);
        }
        if(m.until)card.append(node('small','До '+date(m.until)));
        if(!m.rows?.length)card.append(node('small',preview||m.known?translate('Нет действующих правил'):translate('Открыть профиль при подключении')));
        const actions=node('div',null,'stack');
        actions.append(button(translate('Изменить настройки'),()=>preview?go('edit',m.id):Phone.member(m.id,'edit'),'primary'),
            button(preview?translate('Снять все ограничения'):translate('Снять все ограничения')+' · '+translate('только в демо'),()=>go('release',m.id)),
            button(translate('Перейти в чат'),()=>preview?go('demoChat',m.id):Phone.member(m.id,'chat')));
        host.append(card,actions);
    }else if(screen==='release'){
        intro('Снять ограничения · '+m.name,preview?translate('Подтвердите снятие тестовых правил.'):translate('Для этой связи участник может завершить задание в настройках своего чата. Удалённое снятие пока недоступно.'));
        host.append(button(preview?translate('Подтвердить снятие'):translate('Открыть чат'),()=>{
            if(!preview){Phone.member(m.id,'chat');return}
            m.rows=[];delete m.until;saveDemo(demo);go('profile',m.id);
        }));host.append(button(translate('Назад'),back));
    }else if(screen==='edit'){
        const card=intro('Настройки · '+m.name,'Изменение тестового правила.');
        const label=node('label','Дневной лимит, минут'),field=node('input');field.type='number';field.min=15;field.max=840;field.required=true;field.value=m.minutes;label.append(field);
        card.append(label,button(translate('Сохранить'),()=>{
            if(!field.reportValidity())return;
            m.minutes=Number(field.value);m.rows=[['Весь телефон',m.minutes+' мин/день'],...(m.rows||[]).filter(row=>row[0]!=='Весь телефон')];saveDemo(demo);go('profile',m.id);
        },'primary'));
    }else if(screen==='demoChat')intro('Чат · '+m.name,'Это тестовый участник. Переписка доступна после принятия настоящего приглашения.');
}
function drawJoin(){
    host.replaceChildren();intro('Подключиться к управляющему','Введите полученный код, чтобы посмотреть условия и принять приглашение.');
    host.append(button(translate('Ввести код приглашения'),()=>Phone.open('join'),'primary'));
    const details=node('details');details.append(node('summary',translate('Проверить демо заявки')));
    const form=node('form');const fields=[];
    for(const [label,type,val] of [[translate('Код набора'),'text',''],[translate('Ваше имя'),'text',''],['Ваш лимит, минут в день','number','120']]){
        const l=node('label',label),input=node('input');input.required=true;input.type=type;input.value=val;
        if(type==='number'){input.min=15;input.max=840}else input.maxLength=50;
        fields.push(input);l.append(input);form.append(l);
    }
    const msg=node('p',null,'note');form.append(node('button','Оставить демо заявку'),msg);
    form.onsubmit=e=>{
        e.preventDefault();const [code,name,mins]=fields;
        if(code.value.trim().toUpperCase()!=='DEMO-CONMI'||!name.value.trim()){msg.textContent='Введите DEMO-CONMI и своё имя.';return}
        const d=demoData();d.requests.push({id:'local-'+Date.now(),name:name.value.trim(),minutes:Number(mins.value)});saveDemo(d);
        form.replaceChildren(node('p','Заявка сохранена в деморежиме на этом телефоне.'));
    };
    details.append(node('p','Только на этом телефоне · код DEMO-CONMI','note'),form);host.append(details);
}

