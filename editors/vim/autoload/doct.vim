" A view owns one inspection. Never parse IDs or offsets back out of its text.
function! s:text(value) abort
  return substitute(a:value, '[\x01-\x1f\x7f-\x9f\u061c\u200e\u200f\u2028-\u202e\u2066-\u2069]',
        \ '\=printf("<%04X>", char2nr(submatch(0)))', 'g')
endfunction

function! s:placement(thread) abort
  let loc = a:thread.location
  if loc.state !=# 'attached'
    return loc.state . (has_key(loc, 'reason') ? ': ' . s:text(loc.reason) : '')
  endif
  let moved = loc.start != a:thread.anchor.start
  return printf('attached at bytes [%d, %d)', loc.start, loc.end)
        \ . (moved ? ' (moved from byte ' . a:thread.anchor.start . ')' : '')
endfunction

function! s:target(target) abort
  let t = a:target
  let label = t.kind . ' ' . t.artifact.kind . ' ' . t.artifact.key
  if has_key(t, 'element')
    let label .= ' / ' . t.element
  elseif has_key(t, 'rect')
    let r = t.rect
    let label .= printf(' / %s x=%d y=%d width=%d height=%d',
          \ t.image.path, r.x, r.y, r.width, r.height)
  endif
  return s:text(label)
endfunction

function! s:detail(thread) abort
  let t = a:thread
  let lines = ['Thread: ' . s:text(t.id) . '  ' . t.status . '  by ' . s:text(t.author)
        \ . (get(t, 'unhighlighted', 0) ? '  (unhighlighted)' : ''),
        \ 'Original: ' . s:text(t.original_quote)]
  if has_key(t, 'target')
    call add(lines, 'Target: ' . s:target(t.target))
  endif
  call add(lines, 'Placement: ' . s:placement(t))
  let quote = get(t, 'current_quote', t.anchor.quote)
  if quote !=# t.original_quote
    call add(lines, (t.location.state ==# 'attached' ? 'Current: ' : 'Anchor: ') . s:text(quote))
  endif
  for msg in get(t, 'messages', [])
    call add(lines, '')
    call add(lines, s:text(msg.author) . '  ' . s:text(msg.created_at)
          \ . (has_key(msg, 'edited_at') ? '  (edited)' : ''))
    if get(msg, 'deleted', 0)
      call add(lines, '  [withdrawn]')
    else
      for part in split(msg.body, "\n", 1)
        call add(lines, '  ' . s:text(part))
      endfor
    endif
  endfor
  return lines
endfunction

function! s:render(ctx) abort
  let ctx = a:ctx
  let lines = ['File: ' . s:text(ctx.path), 'Review: ' . s:text(ctx.document_id),
        \ 'Revision: ' . ctx.revision]
  if has_key(ctx, 'thread')
    call add(lines, 'Enter return  r reply  :DoctThreads list  q close')
    call add(lines, 'Draft: :DoctSend to send or :DoctCancel to discard')
    call extend(lines, s:detail(ctx.thread))
    let row = 1
  else
    call add(lines, 'j/k select  Enter inspect  q close')
    let row = len(lines) + 1
    for t in ctx.threads
      let preview = strcharpart(t.original_quote, 0, 48)
      call add(lines, s:text(t.id) . '  ' . t.status . '  ' . s:placement(t)
            \ . '  ' . s:text(t.author) . ': ' . s:text(preview))
    endfor
    if empty(ctx.threads)
      call add(lines, 'No visible threads')
    endif
    let ctx.first = row
  endif

  if !has_key(ctx, 'view')
    noautocmd keepalt botright new
    setlocal buftype=nofile bufhidden=wipe nobuflisted noswapfile noundofile
    setlocal nomodeline undolevels=-1 foldmethod=manual nofoldenable nospell
    setlocal wrap nonumber norelativenumber noscrollbind nocursorbind
    let ctx.view = win_getid()
    nnoremap <silent><buffer> <CR> :<C-U>call doct#command('enter')<CR>
    nnoremap <silent><buffer> r :<C-U>DoctReply<CR>
    nnoremap <silent><buffer> q :<C-U>close<CR>
  endif
  setlocal modifiable
  try
    call setline(1, lines)
    if line('$') > len(lines)
      call deletebufline(bufnr('%'), len(lines) + 1, '$')
    endif
    let b:doct_view = ctx
    call cursor(row, 1)
  finally
    setlocal nomodifiable nomodified
  endtry
endfunction

function! doct#check_view(ctx) abort
  if win_id2win(a:ctx.view) == 0 || getbufvar(winbufnr(a:ctx.view), 'doct_view', {}) isnot a:ctx
    throw 'Discussion view closed or changed; inspect the thread again'
  endif
endfunction

function! doct#sent(ctx, thread) abort
  call doct#check_view(a:ctx)
  noautocmd let focused = win_gotoid(a:ctx.view)
  if !focused
    throw 'Cannot focus the discussion view'
  endif
  let ctx = copy(a:ctx)
  let ctx.thread = a:thread
  call s:render(ctx)
endfunction

function! s:read(ctx) abort
  " A fresh source() has already checked the buffer against the saved file.
  if has_key(a:ctx, 'view')
    call doct#bridge#check(a:ctx)
  endif
  let data = doct#bridge#run(a:ctx, ['threads', a:ctx.path, '--json'])
  call doct#bridge#check(a:ctx)
  if has_key(a:ctx, 'view')
    call doct#check_view(a:ctx)
  endif
  if win_getid() != get(a:ctx, 'view', a:ctx.win)
    throw 'Window changed; inspect the thread again'
  endif
  if data.path !=# a:ctx.path || data.revision !=# a:ctx.revision
    throw 'Source changed; inspect the saved file again'
  endif
  if empty(data.document_id)
    throw 'no initialized adjacent review'
  endif
  if data.document_id !=# get(a:ctx, 'document_id', data.document_id)
    throw 'Review changed; reopen from the source file'
  endif
  return data
endfunction

function! s:find(threads, id) abort
  for thread in a:threads
    if thread.id ==# a:id
      return thread
    endif
  endfor
  throw 'Thread missing or hidden; inspect :DoctThreads again'
endfunction

function! s:open(id) abort
  let origin = exists('b:doct_view') ? b:doct_view : doct#bridge#source()
  let data = s:read(origin)
  let ctx = copy(origin)
  let ctx.document_id = data.document_id
  if has_key(ctx, 'threads')
    unlet ctx.threads ctx.first
  elseif has_key(ctx, 'thread')
    unlet ctx.thread
  endif
  if empty(a:id)
    let ctx.threads = data.threads
  else
    let ctx.thread = s:find(data.threads, a:id)
  endif
  call s:render(ctx)
endfunction

function! s:return(ctx) abort
  let data = s:read(a:ctx)
  let t = s:find(data.threads, a:ctx.thread.id)
  if t.controls[0].guard !=# a:ctx.thread.controls[0].guard || t.location !=# a:ctx.thread.location
    throw 'Thread changed; inspect it again before returning'
  endif
  if t.location.state !=# 'attached'
    throw 'Cannot return: ' . s:placement(t)
  endif
  let pos = doct#bridge#position(a:ctx, t.location.start)
  noautocmd call win_gotoid(a:ctx.win)
  let saved = winsaveview()
  if cursor(pos[0], pos[1]) != 0 || line('.') != pos[0] || col('.') != pos[1]
    call winrestview(saved)
    noautocmd call win_gotoid(a:ctx.view)
    throw 'Vim cannot represent this source position exactly'
  endif
  normal! zv
  noautocmd call win_gotoid(a:ctx.view)
  noautocmd close
  noautocmd call win_gotoid(a:ctx.win)
endfunction

function! doct#command(action, ...) abort
  try
    if a:action ==# 'threads' || a:action ==# 'thread'
      call s:open(a:0 ? a:1 : '')
    elseif a:action ==# 'send'
      call doct#draft#send()
    elseif a:action ==# 'cancel'
      call doct#draft#cancel()
    elseif !exists('b:doct_view')
      throw 'Inspect a discussion with :DoctThreads or :DoctThread ID first'
    elseif a:action ==# 'enter' && has_key(b:doct_view, 'threads')
      let index = line('.') - b:doct_view.first
      if index < 0 || index >= len(b:doct_view.threads)
        throw 'Select a thread row with j/k and press Enter'
      endif
      call s:open(b:doct_view.threads[index].id)
    elseif !has_key(b:doct_view, 'thread')
      throw 'Press Enter on a thread to inspect it first'
    elseif a:action ==# 'reply'
      if b:doct_view.thread.status !=# 'open'
        throw 'Cannot reply to a resolved thread'
      endif
      call doct#bridge#check(b:doct_view)
      call doct#draft#open(b:doct_view)
    else
      call s:return(b:doct_view)
    endif
  catch /^Vim\%((\a\+)\)\=:E36:/
    echohl ErrorMsg
    echomsg 'doct: Not enough room for a review split'
    echohl None
  catch /^\%(Vim\%((\a\+)\)\=:\)\@!/
    echohl ErrorMsg
    echomsg 'doct: ' . s:text(v:exception)
    echohl None
  endtry
endfunction
