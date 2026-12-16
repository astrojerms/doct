scriptencoding utf-8
set noautoread modeline

" Observe editor invocations separately from the driver's fixture commands.
" For the last case let the real reply commit but lose its confirmation.
let g:doct_executable = getcwd() . '/observe doct'
call writefile(['#!/bin/sh',
      \ 'printf "%s\n" "$@" >> argv',
      \ 'if [ "$1" = reply ] && [ -f drop-confirmation ]; then',
      \ '  exec "$DOCT" "$@" >/dev/null',
      \ 'fi',
      \ 'exec "$DOCT" "$@"'], g:doct_executable)
call assert_equal(1, setfperm(g:doct_executable, 'rwx------'))

function! s:refuse(command, reason) abort
  let here = [win_getid(), bufnr('%')]
  let diagnostic = execute(a:command)
  call assert_match('\c' . a:reason, diagnostic, a:command)
  call assert_equal(here, [win_getid(), bufnr('%')], a:command)
  call assert_notmatch('replacement-only\|private-marker', diagnostic)
endfunction

function! s:view() abort
  return join(getline(1, '$'), "\n")
endfunction

function! s:attempts() abort
  return count(readfile('argv'), 'reply')
endfunction

function! s:compose(lines) abort
  DoctReply
  stopinsert
  call assert_equal('nofile', &buftype)
  call assert_false(&swapfile || &undofile || &modeline || buflisted('%'))
  call setline(1, a:lines)
endfunction

function! s:passive() abort
  call assert_equal('nofile', &buftype)
  call assert_false(&modifiable || &swapfile || &modeline)
  call assert_notmatch("[\e\x07]", s:view())
  call assert_false(exists('g:doct_ran'))
  call assert_false(exists('g:doct_opened'))
endfunction

" Opening, failing discovery and inspecting an unsupported format never save,
" initialize or repair anything.
call s:refuse('DoctThreads', 'saved local Markdown')
call writefile(['Still a draft'], 'new.md')
edit new.md
call assert_false(filereadable('argv'))
call setline(1, 'Not saved')
call s:refuse('DoctThreads', 'unsaved')
call assert_equal(['Still a draft'], readfile('new.md'))
call assert_equal('Not saved', getline(1))
edit!
let s:trusted = g:doct_executable
let g:doct_executable = 'doct'
call s:refuse('DoctThreads', 'g:doct_executable')
let g:doct_executable = s:trusted
call s:refuse('DoctThreads', 'no initialized adjacent review')
call assert_false(filereadable('new.md.doct.json'))
let s:future = ['{"version":999,"document_id":"future","threads":[]}']
call writefile(s:future, 'new.md.doct.json', 'b')
call s:refuse('DoctThreads', 'doct failed\|unsupported')
call assert_equal(s:future, readfile('new.md.doct.json', 'b'))

augroup doct_test_resources
  autocmd BufReadCmd https://*,*.svg let g:doct_opened = expand('<amatch>')
augroup END

function! s:literal() abort
  let path = getcwd() . "/- Queue's $(printf old) # % |let g:doct_ran=1|.md"
  call writefile(["Discuss this \e[2Jpassage."], path)
  let body = "First question\e]2;title\x07\n vim: set ts=17:\n![logo](https://example.invalid/logo)"
  call Doct(['comment', path, '--quote', "\e[2Jpassage", '--body', body])
  let file = path . '.doct.json'
  let review = json_decode(join(readfile(file), "\n"))
  let review.threads[0].id = 'one |let g:doct_ran=1| $(printf two)'
  call writefile([json_encode(review)], file)
  execute 'edit ' . fnameescape(path)
  let source = win_getid()
  DoctThreads
  call s:passive()
  execute "normal \<CR>"
  call s:passive()
  call assert_match('First question', s:view())
  call assert_match('example.invalid/logo', s:view())
  let lines = ['private-marker: "quotes" |let g:doct_ran=1|', "  Café's $(printf x)  "]
  call s:compose(lines)
  DoctSend
  call s:passive()
  let t = DoctJSON(['threads', path]).threads[0]
  call assert_equal([body, join(lines, "\n")], map(t.messages, 'v:val.body'))
  DoctReturn
  call assert_equal(source, win_getid())
  call assert_equal(path, expand('%:p'))
  call assert_equal(["Discuss this \e[2Jpassage."], readfile(path))
endfunction
call s:literal()

" The image is present. Only fixture setup grants it; the editor must not.
function! s:regions() abort
  call writefile(['<!-- id: panel -->', '![Queue](panel.svg)'], 'regions.md')
  call writefile(['<svg xmlns="http://www.w3.org/2000/svg" width="80" height="40"><rect width="40" height="20"/></svg>'], 'panel.svg')
  call Doct(['init', 'regions.md'])
  let listing = DoctJSON(['artifacts', 'regions.md', '--asset', 'panel.svg'])
  let image = listing.artifacts[0]
  for x in [1123, 5456]
    let target = {'kind': 'region', 'artifact': image.target.artifact, 'image': image.image,
          \ 'rect': {'x': x, 'y': 100, 'width': 4000, 'height': 6000}}
    call Doct(['comment', 'regions.md', '--asset', 'panel.svg', '--target', json_encode(target),
          \ '--revision', listing.revision, '--expected-document-id', listing.document_id, '--body', 'This box?'])
  endfor
  let before = DoctJSON(['threads', 'regions.md']).threads
  edit regions.md
  execute 'DoctThread ' . before[1].id
  call assert_match('x=5456', s:view())
  call assert_match('detached', s:view())
  call s:refuse('DoctReturn', 'detached')
  call s:compose(['The right one.'])
  DoctSend
  call s:passive()
  let after = DoctJSON(['threads', 'regions.md']).threads
  call assert_equal(before[0], after[0])
  call assert_equal(before[1].target, after[1].target)
  call assert_equal(['This box?', 'The right one.'], map(after[1].messages, 'v:val.body'))
  call assert_equal(-1, index(readfile('argv'), '--asset'))
  close
endfunction
call s:regions()

function! s:source() abort
  return [bufnr('%'), expand('%:p'), line('.'), col('.'), &modified, getline(1, '$')]
endfunction

" Change just one binding after inspection. Compare bytes on both sides of
" the failed send and return, including an identical second review when used.
function! s:stale(change, reason) abort
  let path = a:change . '.md'
  let file = path . '.doct.json'
  let lines = ['# Plan', 'Move this item now.']
  if a:change ==# 'reattach'
    call add(lines, 'Keep this item here.')
  endif
  call writefile(lines, path)
  let text = join(lines, "\n")
  let thread = DoctJSON(['comment', path, '--quote', 'item', '--start', string(stridx(text, 'item')),
        \ '--body', 'Which item?']).thread
  execute 'edit! ' . path
  let source = win_getid()
  execute 'DoctThread ' . thread.id
  let detail = win_getid()
  let draft = ['private-marker ' . a:change, '', ' Keep these bytes. ']
  let attempts = s:attempts()
  call s:compose(draft)
  let compose = win_getid()
  call win_gotoid(source)
  if a:change ==# 'dirty' || a:change ==# 'saved'
    call setline(1, '# Next')
    if a:change ==# 'saved'
      write
    endif
  elseif a:change ==# 'disk'
    call writefile(['# Next', lines[1]], path)
  elseif a:change ==# 'renamed' || a:change ==# 'switched'
    let copy = 'copy-' . path
    call writefile(lines, copy)
    call writefile(readfile(file, 'b'), copy . '.doct.json', 'b')
    execute (a:change ==# 'renamed' ? 'file ' : 'edit ') . copy
  elseif a:change ==# 'replacement'
    let review = json_decode(join(readfile(file), "\n"))
    let review.document_id .= '-other'
    let review.threads[0].messages[0].body = 'replacement-only'
    call writefile([json_encode(review)], file)
    call assert_equal('replacement-only', DoctJSON(['thread', path, thread.id]).thread.messages[0].body)
  elseif a:change ==# 'hidden'
    call Doct(['delete-thread', path, thread.id, '--guard', thread.controls[0].guard])
  elseif a:change ==# 'reattach'
    call Doct(['reattach', path, thread.id, '--quote', 'item', '--start', string(strridx(text, 'item'))])
  elseif a:change ==# 'resolve'
    call Doct(['resolve', path, thread.id])
  else
    call Doct(['reply', path, thread.id, '--body', 'Already answered.'])
  endif
  let state = s:source()
  let disk = readfile(path, 'b')
  let stored = readfile(file, 'b')
  call win_gotoid(compose)
  call assert_equal(attempts, s:attempts(), a:change)
  call s:refuse('DoctSend', 'inspect\|changed\|unsaved\|disk\|draft kept')
  let submitted = s:attempts()
  call assert_inrange(0, 1, submitted - attempts, a:change)
  call assert_equal(draft, getline(1, '$'), a:change)
  DoctCancel
  call assert_true(win_gotoid(detail))
  if !empty(a:reason)
    call s:refuse('DoctReturn', a:reason)
    call assert_notmatch('replacement-only', s:view())
  endif
  close
  call assert_equal(state, s:source(), a:change)
  call assert_equal(submitted, s:attempts(), a:change)
  call assert_equal(disk, readfile(path, 'b'), a:change)
  call assert_equal(stored, readfile(file, 'b'), a:change)
  if exists('copy')
    call assert_equal(disk, readfile(copy, 'b'))
    call assert_equal(stored, readfile(copy . '.doct.json', 'b'))
  endif
  if a:change ==# 'resolve'
    execute 'DoctThread ' . thread.id
    call s:refuse('DoctReply', 'resolved')
    close
  endif
endfunction

call s:stale('dirty', 'unsaved')
call s:stale('disk', 'disk')
call s:stale('saved', 'revision')
call s:stale('renamed', 'path changed')
call s:stale('switched', 'window or buffer changed')
call s:stale('replacement', 'review changed')
call s:stale('hidden', 'missing\|hidden')
call s:stale('reattach', 'thread changed')
call s:stale('resolve', '')
call s:stale('concurrent', '')

" Even a retry that the CLI would reject as stale is an unwanted attempt.
call writefile(['One receipt.'], 'receipt.md')
call Doct(['comment', 'receipt.md', '--quote', 'receipt', '--body', 'Sent?'])
edit receipt.md
call writefile([], 'drop-confirmation')
let s:sent = s:attempts()
let s:source = win_getid()
DoctThreads
execute "normal \<CR>"
call s:compose(['private-marker lost receipt'])
let s:draft = win_getid()
call s:refuse('DoctSend', 'inspect')
call win_gotoid(s:source)
DoctThreads
execute "normal \<CR>"
call assert_match('private-marker lost receipt', s:view())
call win_gotoid(s:draft)
call assert_equal(['private-marker lost receipt'], getline(1, '$'))
DoctCancel
call assert_equal(s:sent + 1, s:attempts())
call assert_notmatch('private-marker', join(readfile('argv'), "\n"))
call assert_notmatch('private-marker', execute('messages') . execute('history cmd') . execute('registers'))
