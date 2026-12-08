export function escapeHtml(value) {
  return String(value ?? '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;');
}

function safeNumber(value) {
  const parsed = Number(value);
  return Number.isFinite(parsed) ? parsed : null;
}

function reportTitle(reviewData, meta) {
  return String(meta.quizTitle || reviewData.quiz_title || 'Quiz Review').trim() || 'Quiz Review';
}

function buildReportHTML(reviewData, meta = {}) {
  const title = reportTitle(reviewData, meta);
  const questions = Array.isArray(reviewData.questions) ? reviewData.questions : [];
  const gradedQuestions = questions.filter((question) => String(question.question_type || '').toUpperCase() !== 'POLL');
  const correctCount = gradedQuestions.filter((question) => question.is_correct === true).length;
  const totalCount = gradedQuestions.length;
  const dateLabel = meta.dateTime || new Date().toLocaleString();
  const score = safeNumber(meta.score);
  const rank = safeNumber(meta.rank);

  const questionMarkup = questions.map((question, questionIndex) => {
    const options = Array.isArray(question.options) ? question.options : [];
    const selected = question.selected_option === null || question.selected_option === undefined
      ? null
      : Number(question.selected_option);
    const correct = safeNumber(question.correct_index);
    const isPoll = String(question.question_type || '').toUpperCase() === 'POLL';
    const status = isPoll ? 'Poll' : selected === null ? 'Unanswered' : question.is_correct ? 'Correct' : 'Incorrect';
    const statusClass = status === 'Correct' ? 'good' : status === 'Incorrect' ? 'bad' : 'neutral';
    const points = safeNumber(question.points_earned);
    const optionMarkup = options.map((option, optionIndex) => {
      const isSelected = selected === optionIndex;
      const isCorrect = correct === optionIndex && !isPoll;
      const classes = ['option'];
      if (isCorrect) classes.push('correct');
      else if (isSelected) classes.push('selected');
      const labels = [];
      if (isSelected && isCorrect) labels.push('Your Answer • Correct');
      else {
        if (isSelected) labels.push('Your Answer');
        if (isCorrect) labels.push('Correct Answer');
      }
      const picked = safeNumber(option.count);
      return `<li class="${classes.join(' ')}"><span>${escapeHtml(String.fromCharCode(65 + optionIndex))}. ${escapeHtml(option.text)}</span><span class="option-meta">${escapeHtml(labels.join(' · '))}${picked === null ? '' : `${labels.length ? ' · ' : ''}${escapeHtml(picked)} picked`}</span></li>`;
    }).join('');

    return `<article class="question-card">
      <header class="question-header"><h2>Question ${questionIndex + 1}</h2><span class="badge ${statusClass}">${escapeHtml(status)}</span></header>
      <p class="question-text">${escapeHtml(question.text)}</p>
      <ul class="options">${optionMarkup}</ul>
      ${points === null ? '' : `<p class="points">Points earned: <strong>${escapeHtml(points)}</strong></p>`}
    </article>`;
  }).join('');

  const scoreLabel = score === null ? '' : `<span><strong>Score</strong>${escapeHtml(score)} pts</span>`;
  const rankLabel = rank === null || rank <= 0 ? '' : `<span><strong>Rank</strong>#${escapeHtml(rank)}</span>`;
  const studentLabel = meta.studentName ? `<span><strong>Student</strong>${escapeHtml(meta.studentName)}</span>` : '';

  return `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${escapeHtml(title)} - Review</title>
<style>
:root{color-scheme:light}*{box-sizing:border-box}body{margin:0;background:#ffffff;color:#0a0a0a;font:15px/1.55 ui-sans-serif,system-ui,-apple-system,"Segoe UI",sans-serif}.report{max-width:860px;margin:0 auto;padding:36px 22px 56px}.report-header{padding:0 0 24px;border-bottom:2px solid #0a0a0a}.eyebrow{margin:0 0 6px;color:#ea580c;font-size:12px;font-weight:700;letter-spacing:.08em;text-transform:uppercase}.report-header h1{margin:0;color:#0a0a0a;font-size:30px;line-height:1.2}.summary{display:flex;flex-wrap:wrap;gap:12px 24px;margin-top:18px;color:#404040;font-size:13px;font-variant-numeric:tabular-nums}.summary span{display:grid;gap:2px}.summary strong{color:#737373;font-size:11px;letter-spacing:.06em;text-transform:uppercase}.questions{display:grid;gap:16px;margin-top:24px}.question-card{padding:20px;background:#ffffff;border:1px solid #d4d4d4;border-radius:10px;break-inside:avoid;page-break-inside:avoid}.question-header{display:flex;align-items:center;justify-content:space-between;gap:12px}.question-header h2{margin:0;color:#0a0a0a;font-size:15px;font-weight:700}.badge{display:inline-flex;padding:3px 9px;border-radius:6px;font-size:11px;font-weight:700;border:1px solid transparent}.badge.good{background:#dcfce7;border-color:#86efac;color:#15803d}.badge.bad{background:#fee2e2;border-color:#fca5a5;color:#b91c1c}.badge.neutral{background:#f4f4f5;border-color:#d4d4d8;color:#27272a}.question-text{margin:13px 0 14px;color:#0a0a0a;font-size:17px;font-weight:650;white-space:pre-wrap}.options{display:grid;gap:8px;margin:0;padding:0;list-style:none}.option{display:flex;justify-content:space-between;align-items:flex-start;gap:16px;padding:10px 12px;border:1px solid #e5e5e5;border-radius:8px;color:#262626;white-space:pre-wrap}.option.correct{background:#f0fdf4;border-color:#22c55e;color:#14532d}.option.selected:not(.correct){background:#fef2f2;border-color:#ef4444;color:#7f1d1d}.option-meta{flex-shrink:0;color:#525252;font-size:11px;font-weight:650;text-align:right;font-variant-numeric:tabular-nums}.points{margin:14px 0 0;color:#525252;font-size:13px;font-variant-numeric:tabular-nums}.points strong{color:#0a0a0a}.empty{padding:24px;border:1px dashed #d4d4d4;border-radius:10px;background:#fafafa;color:#525252;text-align:center}
@media(max-width:600px){.report{padding:24px 14px 36px}.report-header h1{font-size:25px}.question-card{padding:15px}.option{flex-direction:column;gap:4px}.option-meta{text-align:left}}
@media print{body{background:#fff;color:#0a0a0a;font-size:11pt}.report{max-width:none;padding:0}.report-header{padding-bottom:14px;border-bottom-color:#f97316}.report-header h1{font-size:24pt}.summary{gap:8px 18px}.questions{gap:10px;margin-top:16px}.question-card{padding:14px;border:1px solid #a3a3a3;border-radius:6px;break-inside:avoid;page-break-inside:avoid}.question-text{font-size:13pt}.option{padding:7px 9px}.badge,.option{print-color-adjust:exact;-webkit-print-color-adjust:exact}}
</style></head><body><main class="report"><header class="report-header"><p class="eyebrow">Quiz Review</p><h1>${escapeHtml(title)}</h1><div class="summary">${studentLabel}${scoreLabel}${rankLabel}<span><strong>Date / Time</strong>${escapeHtml(dateLabel)}</span><span><strong>Summary</strong>${escapeHtml(correctCount)} / ${escapeHtml(totalCount)} Correct</span></div></header><section class="questions">${questionMarkup || '<p class="empty">No questions are available in this review.</p>'}</section></main></body></html>`;
}

function filenameForTitle(title) {
  const normalized = String(title || 'quiz-review').normalize('NFKD').replace(/[\u0300-\u036f]/g, '');
  const safe = normalized.replace(/[^a-zA-Z0-9._-]+/g, '-').replace(/^-+|-+$/g, '').slice(0, 100);
  return `${safe || 'quiz-review'}-review.html`;
}

export function downloadReviewReport(reviewData, meta = {}) {
  const html = buildReportHTML(reviewData || {}, meta);
  const blob = new Blob([html], { type: 'text/html;charset=utf-8' });
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement('a');
  anchor.href = url;
  anchor.download = filenameForTitle(reportTitle(reviewData || {}, meta));
  document.body.appendChild(anchor);
  anchor.click();
  anchor.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 1000);
}

export function printReviewReport(reviewData, meta = {}) {
  const html = buildReportHTML(reviewData || {}, meta);
  const printWindow = window.open('', '_blank');
  if (!printWindow) {
    downloadReviewReport(reviewData, meta);
    return false;
  }
  printWindow.opener = null;
  let printStarted = false;
  const startPrint = () => {
    if (printStarted || printWindow.closed) return;
    printStarted = true;
    printWindow.focus();
    printWindow.print();
  };
  printWindow.addEventListener('load', startPrint, { once: true });
  printWindow.document.open();
  printWindow.document.write(html);
  printWindow.document.close();
  window.setTimeout(startPrint, 300);
  return true;
}