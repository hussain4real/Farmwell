<?php

namespace App\Http\Requests\Finance;

use App\Http\Requests\Finance\Concerns\ResolvesFinanceRequestData;
use App\Models\Budget;
use App\Support\Money;
use Illuminate\Contracts\Validation\ValidationRule;
use Illuminate\Foundation\Http\FormRequest;

class StoreBudgetLineRequest extends FormRequest
{
    use ResolvesFinanceRequestData;

    public function authorize(): bool
    {
        $budget = $this->route('budget');

        return $budget instanceof Budget
            && $budget->team_id === $this->team()->id
            && $this->authorizeFinanceManagement();
    }

    /**
     * @return array<string, ValidationRule|array<mixed>|string>
     */
    public function rules(): array
    {
        $assistantUpdate = $this->attributes->getBoolean('farmwell_assistant_write')
            && $this->routeIs('finance.budget-lines.update');

        return [
            'expense_category_id' => ['nullable', 'integer', $this->categoryRule()],
            'description' => [...($assistantUpdate ? ['sometimes'] : []), 'required', 'string', 'max:255'],
            'planned_amount' => ['required', 'numeric', 'min:0', 'max:'.Money::toDecimal(PHP_INT_MAX), 'regex:/^\d+(\.\d{1,2})?$/D'],
            'sort_order' => ['sometimes', 'required', 'integer', 'min:0', 'max:500'],
        ];
    }

    /**
     * @return array<string, mixed>
     */
    public function lineAttributes(): array
    {
        return [
            ...$this->safe()->only(['expense_category_id', 'description', 'sort_order']),
            'planned_amount_minor' => Money::toMinorUnit((string) $this->validated('planned_amount')),
        ];
    }
}
