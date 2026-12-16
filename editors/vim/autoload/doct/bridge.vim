" Only an explicit, absolute executable from the reviewer's configuration.
function! s:executable() abort
  let path = get(g:, 'doct_executable', '')
  if type(path) != v:t_string || path !~# '^/' || !executable(path)
    throw 'Set g:doct_executable to the absolute path of a trusted doct binary'
  endif
  return resolve(path)
endfunction

function! s:eol(buf) abort
  return getbufvar(a:buf, '&fileformat') ==# 'dos' ? "\r\n" : "\n"
endfunction

function! s:revision(buf, path) abort
  if getbufvar(a:buf, '&modified')
    throw 'Source has unsaved changes; save and inspect again'
  endif
  if &encoding !=# 'utf-8' || getbufvar(a:buf, '&binary')
        \ || index(['', 'utf-8'], getbufvar(a:buf, '&fileencoding')) < 0
        \ || index(['unix', 'dos'], getbufvar(a:buf, '&fileformat')) < 0
    throw 'Use a UTF-8 text buffer with LF or CRLF endings'
  endif
  if getbufvar(a:buf, '&buftype') !=# '' || a:path !~? '\m^/.*\.\%(md\|markdown\)$'
        \ || stridx(a:path, '://') >= 0 || getftype(resolve(a:path)) !=# 'file'
    throw 'Open a saved local Markdown file (.md or .markdown)'
  endif
  try
    let disk = readfile(a:path, 'b')
  catch /^Vim/
    throw 'Cannot read the saved Markdown file'
  endtry
  let lines = getbufline(a:buf, 1, '$')
  " Vim represents NUL within a line as NL. Reject before joining either list.
  if match(lines, "\n") >= 0 || match(disk, "\n") >= 0
    throw 'Vim cannot represent NUL in the Markdown source'
  endif
  let bom = getbufvar(a:buf, '&bomb') ? "\ufeff" : ''
  let eol = s:eol(a:buf)
  " Empty files also have one empty buffer line, but no line terminator.
  if getbufvar(a:buf, '&endofline') && !(len(disk) <= 1 && get(disk, 0, '') ==# bom && lines ==# [''])
    call add(lines, '')
  endif
  let bytes = bom . join(lines, eol)
  if bytes !=# join(disk, "\n")
    throw 'Source buffer differs from disk; inspect the saved file again'
  endif
  return 'sha256:' . sha256(bytes)
endfunction

function! doct#bridge#source() abort
  if !has('unix') || !(has('nvim') || (v:version >= 901 && has('job') && has('channel')))
        \ || !exists('*sha256') || !exists('*json_decode')
    throw 'Use Vim 9.1 with jobs, channels, SHA-256 and JSON, or Neovim on Unix'
  endif
  let buf = bufnr('%')
  let path = getbufinfo(buf)[0].name
  let revision = s:revision(buf, path)
  return {'buf': buf, 'win': win_getid(), 'path': path, 'resolved': resolve(path),
        \ 'revision': revision, 'exe': s:executable()}
endfunction

function! doct#bridge#check(ctx) abort
  let ctx = a:ctx
  if win_id2win(ctx.win) == 0 || winbufnr(ctx.win) != ctx.buf
    throw 'The source window or buffer changed; inspect the file again'
  endif
  if getbufinfo(ctx.buf)[0].name !=# ctx.path || resolve(ctx.path) !=# ctx.resolved
    throw 'The source path changed; inspect the file again'
  endif
  if s:revision(ctx.buf, ctx.path) !=# ctx.revision
    throw 'The source revision changed; inspect the saved file again'
  endif
  if s:executable() !=# ctx.exe
    throw 'g:doct_executable changed; inspect the file again'
  endif
endfunction

" Convert a zero-based file byte to a one-based Vim line and byte column.
function! doct#bridge#position(ctx, offset) abort
  let buf = a:ctx.buf
  let byte = a:offset - (getbufvar(buf, '&bomb') ? 3 : 0)
  let separator = strlen(s:eol(buf))
  let row = 1
  for text in getbufline(buf, 1, '$')
    if byte < 0
      break
    endif
    if byte < strlen(text)
      " A composing character can be a valid source start but not a cursor.
      if byteidx(text, charidx(text, byte)) == byte
        return [row, byte + 1]
      endif
      break
    endif
    let byte -= strlen(text) + separator
    let row += 1
  endfor
  throw 'Vim cannot represent this source position exactly'
endfunction

let s:timeout = 10000

" Neither stderr nor decoding errors may echo arbitrary text into :messages.
" Use raw pipes, never Vim's JSON channel (which supports remote commands).
function! s:vim(argv, body) abort
  let chunks = []
  let closed = []
  let job = job_start(a:argv, {'mode': 'raw', 'err_io': 'null',
        \ 'in_io': empty(a:body) ? 'null' : 'pipe',
        \ 'out_cb': {channel, data -> add(chunks, data)},
        \ 'close_cb': {channel -> add(closed, 1)}})
  if job_status(job) ==# 'fail'
    throw 'Cannot start doct; check g:doct_executable'
  endif
  try
    let start = reltime()
    if !empty(a:body)
      call ch_sendraw(job, a:body)
      call ch_close_in(job)
    endif
    " Exit can precede the last stdout callback, or vice versa.
    while job_status(job) ==# 'run' || empty(closed)
      if reltimefloat(reltime(start)) * 1000 >= s:timeout
        throw 'doct timed out'
      endif
      sleep 5m
    endwhile
    let info = job_info(job)
    if !empty(info.termsig)
      throw 'doct was interrupted'
    endif
    return [info.exitval, join(chunks, '')]
  finally
    if job_status(job) ==# 'run'
      call job_stop(job, 'kill')
    endif
  endtry
endfunction

function! s:nvim(argv, body) abort
  let opts = {'stdout_buffered': v:true, 'stdin': empty(a:body) ? 'null' : 'pipe'}
  let job = jobstart(a:argv, opts)
  if job <= 0
    throw 'Cannot start doct; check g:doct_executable'
  endif
  let status = -1
  try
    if !empty(a:body)
      if !chansend(job, a:body)
        throw 'Cannot write to doct'
      endif
      call chanclose(job, 'stdin')
    endif
    let status = jobwait([job], s:timeout)[0]
    if status == -1
      throw 'doct timed out'
    endif
    return [status, join(get(opts, 'stdout', []), "\n")]
  finally
    if status < 0
      call jobstop(job)
    endif
  endtry
endfunction

function! s:digest(value) abort
  return type(a:value) == v:t_string && a:value =~# '\m^sha256:[0-9a-f]\{64}$'
endfunction

function! s:valid(thread) abort
  let t = a:thread
  let loc = t.location
  return type(t.id) == v:t_string && !empty(t.id) && index(['open', 'resolved'], t.status) >= 0
        \ && type(t.author) == v:t_string && type(t.original_quote) == v:t_string
        \ && type(t.anchor.quote) == v:t_string && type(t.anchor.start) == v:t_number
        \ && type(t.controls) == v:t_list && t.controls[0].id is# t.id && s:digest(t.controls[0].guard)
        \ && type(t.messages) == v:t_list && index(['attached', 'ambiguous', 'detached'], loc.state) >= 0
        \ && (loc.state !=# 'attached' || (type(loc.start) == v:t_number && loc.start >= 0
        \ && type(loc.end) == v:t_number && loc.end > loc.start))
endfunction

function! s:decode(output, listing) abort
  let invalid = 'doct returned an invalid response; inspect the review again'
  " The CLI emits one complete JSON record. Reject encoded NUL before Vim can
  " truncate a value (including an ID). A literal escaped backslash is safe.
  if stridx(a:output, "\n") != strlen(a:output) - 1 || empty(a:output)
        \ || (stridx(a:output, '\u0000') >= 0 && substitute(a:output, '\\\\', '', 'g') =~# '\\u0000')
    throw invalid
  endif
  try
    let data = json_decode(a:output)
    if type(data.path) != v:t_string || type(data.document_id) != v:t_string || !s:digest(data.revision)
      throw invalid
    endif
    let threads = a:listing ? data.threads : [data.thread]
    if type(threads) != v:t_list
      throw invalid
    endif
    for thread in threads
      if !s:valid(thread)
        throw invalid
      endif
      for msg in thread.messages
        if type(msg.author) != v:t_string || type(msg.body) != v:t_string || type(msg.created_at) != v:t_string
          throw invalid
        endif
      endfor
    endfor
    return data
  catch /^Vim/
    throw invalid
  endtry
endfunction

function! doct#bridge#run(ctx, argv, ...) abort
  if s:executable() !=# a:ctx.exe
    throw 'g:doct_executable changed; inspect the file again'
  endif
  let argv = [a:ctx.exe] + a:argv
  let body = a:0 ? a:1 : ''
  try
    let [status, output] = has('nvim') ? s:nvim(argv, body) : s:vim(argv, body)
  catch /^Vim/
    throw 'doct failed; check g:doct_executable and inspect the review again'
  endtry
  if status != 0
    throw printf('doct failed (exit %d); check the local review and inspect again', status)
  endif
  return s:decode(output, a:argv[0] ==# 'threads')
endfunction
