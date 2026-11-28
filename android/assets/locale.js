const language=window.Phone?Phone.language():'ru';
const conmiWords=window.Phone?JSON.parse(Phone.dictionary()):{};
const translate=key=>Object.prototype.hasOwnProperty.call(conmiWords,key)?conmiWords[key]:key;
document.documentElement.lang=language;
document.documentElement.dir=language==='ar'?'rtl':'ltr';
// Only translate the initial, static document before any user content is rendered.
const walker=document.createTreeWalker(document.body||document.documentElement,NodeFilter.SHOW_TEXT);
while(walker.nextNode()){
    const n=walker.currentNode;
    if(n.parentElement.closest('script,style'))continue;
    const key=n.nodeValue.trim();
    if(key && conmiWords[key])n.nodeValue=n.nodeValue.replace(key,()=>conmiWords[key]);
}
document.querySelectorAll('[placeholder],[aria-label]').forEach(el=>{
    for(const attr of ['placeholder','aria-label'])if(el.hasAttribute(attr))el.setAttribute(attr,translate(el.getAttribute(attr)));
});