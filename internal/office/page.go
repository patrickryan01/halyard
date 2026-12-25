package office

import (
	"html/template"
	"io/fs"
)

// The page one open document is drawn on. Hearth draws it with its Svelte app; the editor itself is richdoc.js, which sets itself up on
// the element that carries data-richdoc once the page says it has drawn new markup (the hearth:load event), so this page is that
// element, the same stylesheets and the same scripts, and nothing of Hearth's menus. local.js is Halyard's own: it gives the editor the
// computer's save and export, and the keys of the window.
var pageTmpl = template.Must(template.New("write").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}}</title>
<script>(function(){var s=null;try{s=localStorage.getItem("hearth-theme")}catch(e){}var d="dark";try{if(matchMedia("(prefers-color-scheme: light)").matches)d="day"}catch(e){}document.documentElement.setAttribute("data-theme",s==="day"||s==="dark"?s:d)})();</script>
<link rel="icon" href="/favicon.ico" sizes="any">
<link rel="stylesheet" href="/static/hearth.css">
<link rel="stylesheet" href="/static/shell.css">
<style>html,body{height:100%;margin:0}body{overflow:hidden}.app.embed{display:block;height:100%;background-image:none}.app.embed .workspace{height:100%}.app.embed .workspace>footer{display:none}main{height:100%;box-sizing:border-box;padding:0}.hc-head-home,.hc-share,.hc-head a.hc-link,button[aria-label^="Comment on the selected"],button[aria-label^="Listen to this tab"]{display:none!important}</style>
</head>
<body data-doc="{{.ID}}" data-local="1">
<div class="app embed edfit"><div class="workspace"><main class="wide fill ed" data-screen="write" id="main">
<section class="write-page"><div class="row spread write-head"><form method="post" action="/write/{{.ID}}/title" class="row"><input name="title" class="write-title" value="{{.Title}}" aria-label="Name of the document" title="{{.Path}}"><button type="submit" class="ghost small">Rename</button></form></div><div class="rd" data-richdoc="{{.ID}}" data-edit="1" data-comment="0" aria-label="Document"></div></section>
</main></div></div>
<script src="/static/local.js"></script>
<script src="/static/ui.js"></script><script src="/static/editor.js"></script><script src="/static/live.js"></script><script src="/static/collab.js"></script><script src="/static/chrome.js"></script><script src="/static/scripting.js"></script><script src="/static/inputtools.js"></script><script src="/static/richdoc.js"></script>
<script>window.addEventListener("load",function(){var m=document.getElementById("main");m.dispatchEvent(new CustomEvent("hearth:load",{bubbles:true,detail:{elt:m}}))});</script>
</body>
</html>
`))

// The page of one open spreadsheet: the element sheetsui.js sets itself up on (data-sheet), the head it builds the title and the Download menu from, and the scripts.
var sheetTmpl = template.Must(template.New("sheet").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}}</title>
<script>(function(){var s=null;try{s=localStorage.getItem("hearth-theme")}catch(e){}var d="dark";try{if(matchMedia("(prefers-color-scheme: light)").matches)d="day"}catch(e){}document.documentElement.setAttribute("data-theme",s==="day"||s==="dark"?s:d)})();</script>
<link rel="icon" href="/favicon.ico" sizes="any">
<link rel="stylesheet" href="/static/hearth.css">
<link rel="stylesheet" href="/static/shell.css">
<style>html,body{height:100%;margin:0}body{overflow:hidden}.app.embed{display:block;height:100%;background-image:none}.app.embed .workspace{height:100%}.app.embed .workspace>footer{display:none}main{height:100%;box-sizing:border-box;padding:0}.hc-head-home,.hc-share,.hc-head a.hc-link,button[aria-label^="Comment on the selected"],button[aria-label^="Listen to this tab"]{display:none!important}</style>
</head>
<body data-doc="{{.ID}}" data-local="1" data-kind="sheet">
<div class="app embed edfit"><div class="workspace"><main class="wide fill ed" data-screen="sheet" id="main">
<section class="sheet-page"><div class="row spread sheet-head"><form method="post" action="/sheets/{{.ID}}/title" class="row"><input name="title" class="sheet-title" value="{{.Title}}" aria-label="Name of the sheet" title="{{.Path}}"><button type="submit" class="ghost small">Rename</button></form><span class="row small"><a class="chip" href="/sheets/{{.ID}}/export/xlsx">Download Excel</a><a class="chip" href="/sheets/{{.ID}}/export/csv">Download CSV</a><a class="chip" href="/sheets/{{.ID}}/export/tsv">Download TSV</a><a class="chip" href="/sheets/{{.ID}}/export/ods">Download OpenDocument</a><a class="chip" href="/sheets/{{.ID}}/export/pdf">Download PDF</a><a class="chip" href="/sheets/{{.ID}}/export/html">Download web page</a></span></div><div class="sheet" data-sheet="{{.ID}}" data-edit="1" aria-label="Spreadsheet"></div></section>
</main></div></div>
<script src="/static/local.js"></script>
<script src="/static/ui.js"></script><script src="/static/editor.js"></script><script src="/static/live.js"></script><script src="/static/collab.js"></script><script src="/static/chrome.js"></script><script src="/static/scripting.js"></script><script src="/static/inputtools.js"></script><script src="/static/sheets.js"></script><script src="/static/sheetsui.js"></script>
<script>window.addEventListener("load",function(){var m=document.getElementById("main");m.dispatchEvent(new CustomEvent("hearth:load",{bubbles:true,detail:{elt:m}}))});</script>
</body>
</html>
`))

// The page of one open presentation: the element slidesui.js sets itself up on (data-deck) and its head.
var deckTmpl = template.Must(template.New("deck").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}}</title>
<script>(function(){var s=null;try{s=localStorage.getItem("hearth-theme")}catch(e){}var d="dark";try{if(matchMedia("(prefers-color-scheme: light)").matches)d="day"}catch(e){}document.documentElement.setAttribute("data-theme",s==="day"||s==="dark"?s:d)})();</script>
<link rel="icon" href="/favicon.ico" sizes="any">
<link rel="stylesheet" href="/static/hearth.css">
<link rel="stylesheet" href="/static/shell.css">
<style>html,body{height:100%;margin:0}body{overflow:hidden}.app.embed{display:block;height:100%;background-image:none}.app.embed .workspace{height:100%}.app.embed .workspace>footer{display:none}main{height:100%;box-sizing:border-box;padding:0}.hc-head-home,.hc-share,.hc-head a.hc-link,button[aria-label^="Comment on the selected"],button[aria-label^="Listen to this tab"]{display:none!important}</style>
</head>
<body data-doc="{{.ID}}" data-local="1" data-kind="deck">
<div class="app embed edfit"><div class="workspace"><main class="wide fill ed" data-screen="deck" id="main">
<section class="deck-page"><div class="row deck-head"><form method="post" action="/slides/{{.ID}}/title" class="row"><input name="title" class="sheet-title deck-title" value="{{.Title}}" aria-label="Name of the presentation. Press Enter to rename." title="{{.Path}}"></form></div><div class="deck" data-deck="{{.ID}}" data-edit="1" aria-label="Presentation"></div></section>
</main></div></div>
<script src="/static/local.js"></script>
<script src="/static/ui.js"></script><script src="/static/editor.js"></script><script src="/static/live.js"></script><script src="/static/collab.js"></script><script src="/static/chrome.js"></script><script src="/static/scripting.js"></script><script src="/static/inputtools.js"></script><script src="/static/deck.js"></script><script src="/static/slidesui.js"></script>
<script>window.addEventListener("load",function(){var m=document.getElementById("main");m.dispatchEvent(new CustomEvent("hearth:load",{bubbles:true,detail:{elt:m}}))});</script>
</body>
</html>
`))

var _ fs.FS
